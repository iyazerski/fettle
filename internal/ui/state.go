package ui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/dictation"
	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/loginitem"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/prompts"
	"github.com/iyazerski/fettle/internal/rich"
	"github.com/iyazerski/fettle/internal/settings"
	"github.com/iyazerski/fettle/internal/update"
)

const (
	panelWidth    = 560
	panelMinWidth = 480
	panelMinH     = 140
	panelMaxH     = 760
	topMargin     = 120.0
	wordGap       = 6.0
	pasteDelay    = 120 * time.Millisecond

	appleIntelligenceURL = "x-apple.systempreferences:com.apple.Siri-Settings.extension"
	levelsKept           = 80
)

type PageKind uint8

const (
	PageMain PageKind = iota
	PageSettings
	PageOnboarding
)

type OnboardingStep int

const (
	StepWelcome OnboardingStep = iota
	StepModel
	StepAccess
	StepDone
)

type ModelsKind uint8

const (
	ModelsIdle ModelsKind = iota
	ModelsLoading
	ModelsReady
	ModelsFailed
)

type ModelsState struct {
	Kind   ModelsKind
	Ticket Ticket
	Cancel context.CancelFunc
	List   []string
	Err    string
}

type LoginKind uint8

const (
	LoginIdle LoginKind = iota
	LoginWaiting
	LoginFailed
)

type LoginState struct {
	Kind   LoginKind
	Ticket Ticket
	Cancel context.CancelFunc
	Err    string
}

type UpdateKind uint8

const (
	UpdateIdle UpdateKind = iota
	UpdateChecking
	UpdateLatest
	UpdateAvailable
	UpdateInstalling
	UpdateFailed
)

type UpdateState struct {
	Kind    UpdateKind
	Version string
	Err     string
}

type DictationKind uint8

const (
	DictationNone DictationKind = iota
	DictationAsking
	DictationListening
	DictationWriting
)

type DictationState struct {
	Kind       DictationKind
	Ticket     Ticket
	Stopping   bool
	StartedAt  time.Time
	Took       time.Duration
	Levels     []float32
	Transcript dictation.Transcript
	Words      string
	TimerStop  chan struct{}
	StopTimer  *time.Timer
	WriteStop  context.CancelFunc
}

type OriginKind uint8

const (
	OriginNone OriginKind = iota
	OriginSelection
	OriginUnderline
)

type Origin struct {
	Kind      OriginKind
	Selection *native.Copied
	Underline *Target
}

type State struct {
	Win          *mygo.Window
	Tray         *mygo.Tray
	HTTP         *http.Client
	OnDevice     llm.OnDeviceDriver
	Settings     settings.Settings
	SettingsPath string
	Saver        *Saver
	Checker      Checker

	SystemLocale i18n.Locale
	OnDeviceStat llm.Availability
	Trusted      bool
	AskedAccess  bool
	Pinned       bool

	Page      PageKind
	Step      OnboardingStep
	Draft     Draft
	Dict      DictationState
	Models    ModelsState
	Login     LoginState
	Update    UpdateState
	FormError string

	RegisteredShortcut string
	Capturing          bool
	OverWord           *native.Rect
	Origin             Origin
	LastHeight         int

	// Reactive signals driving MyGo UI bindings.
	SourceSig       *ui.Signal[string]
	ShowChangesSig  *ui.Signal[bool]
	APIBaseSig      *ui.Signal[string]
	APIKeySig       *ui.Signal[string]
	ShortcutSig     *ui.Signal[ui.KeyShortcut]
	ProviderIdx     *ui.Signal[int]
	AppearanceIdx   *ui.Signal[int]
	ReasoningSig    *ui.Signal[bool]
	AtLoginSig      *ui.Signal[bool]
	MenuBarSig      *ui.Signal[bool]
	UnderlineSig    *ui.Signal[bool]
	LangPickerOpen  *ui.Signal[bool]
	StylePickerOpen *ui.Signal[bool]
	DarkSig         *ui.Signal[bool]
	Tick            *ui.Signal[int]
	AnswerTick      *ui.Signal[int]
	DictTick        *ui.Signal[int]

	shortcutRecording bool
	syncingForm       bool
	quitting          bool
	winVisible        atomic.Bool
	refreshMu         sync.Mutex
	refreshedFrom     string
	refreshedAuth     *settings.ChatGptAuth
	onMain            func(func())
	copyToClipboard   func(string)
	quitApp           func()
}

func NewState(cfg settings.Settings, cfgPath string, onDevice llm.OnDeviceDriver) *State {
	if onDevice == nil {
		onDevice = native.OnDevice{}
	}
	sc, _ := ui.ParseKeyShortcut(cfg.Shortcut)
	sysLoc := i18n.FromPreferred(native.PreferredLanguages())

	s := &State{
		HTTP:            llm.NewHTTPClient(),
		OnDevice:        onDevice,
		Settings:        cfg,
		SettingsPath:    cfgPath,
		SystemLocale:    sysLoc,
		OnDeviceStat:    onDevice.Availability(),
		Trusted:         native.AccessibilityTrusted(),
		Page:            PageMain,
		Step:            StepWelcome,
		Draft:           NewDraft(),
		SourceSig:       ui.NewSignal(""),
		ShowChangesSig:  ui.NewSignal(true),
		APIBaseSig:      ui.NewSignal(cfg.APIBase),
		APIKeySig:       ui.NewSignal(cfg.Credentials.APIKey),
		ShortcutSig:     ui.NewSignal(sc),
		ProviderIdx:     ui.NewSignal(providerIndex(cfg.Provider)),
		AppearanceIdx:   ui.NewSignal(appearanceIndex(cfg.Appearance)),
		ReasoningSig:    ui.NewSignal(cfg.ReasoningEnabled),
		AtLoginSig:      ui.NewSignal(loginitem.Enabled()),
		MenuBarSig:      ui.NewSignal(cfg.MenuBar),
		UnderlineSig:    ui.NewSignal(cfg.UnderlineMistakes),
		LangPickerOpen:  ui.NewSignal(false),
		StylePickerOpen: ui.NewSignal(false),
		DarkSig:         ui.NewSignal(false),
		Tick:            ui.NewSignal(0),
		AnswerTick:      ui.NewSignal(0),
		DictTick:        ui.NewSignal(0),
		onMain:          mygo.RunOnMain,
		copyToClipboard: func(text string) { mygo.Clipboard.WriteText(text) },
	}
	s.quitApp = func() {
		s.quitting = true
		mygo.App.Quit()
	}
	s.Saver = NewSaver(cfg, cfgPath, func(err error) {
		s.post(func() {
			s.report(i18n.Fill(s.T().SaveFailed, err.Error()))
		})
	})
	return s
}

func (s *State) post(fn func()) {
	if s.onMain != nil {
		s.onMain(fn)
	} else {
		fn()
	}
}

func (s *State) bump() {
	s.Tick.Set(s.Tick.Get() + 1)
}

func (s *State) bumpAnswer() {
	s.AnswerTick.Set(s.AnswerTick.Get() + 1)
}

func (s *State) bumpDict() {
	s.DictTick.Set(s.DictTick.Get() + 1)
}

func (s *State) Locale() i18n.Locale {
	if s.Settings.AppLanguage != nil {
		return i18n.Locale(*s.Settings.AppLanguage)
	}
	return s.SystemLocale
}

func (s *State) T() *i18n.Strings {
	return s.Locale().Strings()
}

func (s *State) IsDark() bool {
	return s.Settings.Appearance.Dark(s.DarkSig.Get())
}

func (s *State) Started(background bool) {
	s.DarkSig.Set(mygo.Theme.IsDark())
	mygo.Theme.OnUpdated(func() {
		s.DarkSig.Set(mygo.Theme.IsDark())
		s.bump()
	})
	s.applyAppearance()
	s.registerSavedShortcut()
	s.applyMenuBar()
	s.applyUnderlines()

	fmt.Fprintf(os.Stderr, "%s %s is running; %s opens it\n", appinfo.Name(), appinfo.Version, s.Settings.Shortcut)
	if !s.Settings.Onboarded {
		s.OpenOnboarding()
	} else if !background {
		s.OpenSettings()
	}
}

func (s *State) CreateWindow() *mygo.Window {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:         appinfo.Name(),
		Width:         panelWidth,
		Height:        220,
		MinWidth:      panelMinWidth,
		MaxWidth:      700,
		MinHeight:     panelMinH,
		MaxHeight:     panelMaxH,
		Panel:         true,
		Frameless:     true,
		Transparent:   true,
		Vibrancy:      mygo.VibrancyMenu,
		CornerRadius:  16,
		Hidden:        true,
		DisableResize: true,
		AlwaysOnTop:   true,
		Content:       ui.View(s.View),
	})
	w.OnBlur(func() {
		s.Blurred()
	})
	w.OnMove(func() {
		s.OverWord = nil
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if s.quitting {
			return
		}
		e.PreventDefault()
		s.Hide()
	})
	native.ConfigurePanel()
	s.Win = w
	return w
}

func (s *State) resizeToContent(h int) {
	if s.Win == nil {
		return
	}
	clamped := max(panelMinH, min(panelMaxH, h))
	if clamped == s.LastHeight {
		return
	}
	s.LastHeight = clamped
	s.Win.SetContentSize(panelWidth, clamped)
	if s.OverWord != nil && s.Win.IsVisible() {
		if x, y, ok := native.OverWord(*s.OverWord, panelWidth, float64(clamped), wordGap); ok {
			s.Win.SetPosition(int(x), int(y))
		}
	}
}

func (s *State) applyAppearance() {
	switch s.Settings.Appearance {
	case settings.AppearanceLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case settings.AppearanceDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (s *State) applyMenuBar() {
	if !s.Settings.MenuBar {
		if s.Tray != nil {
			s.Tray.Destroy()
			s.Tray = nil
		}
		return
	}
	if s.Tray == nil {
		tr, err := mygo.NewTray(mygo.TrayOptions{
			ID:             appinfo.BundleID(),
			Icon:           trayIconPNG(appinfo.Dev),
			IconIsTemplate: true,
			ToolTip:        appinfo.Name(),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "creating tray icon: %v\n", err)
			return
		}
		s.Tray = tr
	}
	s.refreshTrayMenu()
}

func (s *State) refreshTrayMenu() {
	if s.Tray == nil {
		return
	}
	t := s.T()
	m := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: t.OpenFettle,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) { s.OpenFromMenuBar() },
		},
		{
			Label:       t.Settings + "…",
			Accelerator: "CmdOrCtrl+,",
			Click:       func(_ *mygo.MenuItem, _ *mygo.Window) { s.OpenSettings() },
		},
		mygo.Separator(),
		{
			Label:       t.Quit,
			Accelerator: "CmdOrCtrl+Q",
			Click:       func(_ *mygo.MenuItem, _ *mygo.Window) { s.quitApp() },
		},
	})
	s.Tray.SetMenu(m)
}

func (s *State) unregisterShortcut() {
	if s.RegisteredShortcut != "" {
		mygo.GlobalShortcut.Unregister(s.RegisteredShortcut)
		s.RegisteredShortcut = ""
	}
}

func (s *State) registerSavedShortcut() {
	s.unregisterShortcut()
	if strings.TrimSpace(s.Settings.Shortcut) == "" {
		return
	}
	sc, err := ui.ParseKeyShortcut(s.Settings.Shortcut)
	if err != nil {
		s.FormError = i18n.Fill(s.T().ShortcutBroken, err.Error())
		return
	}
	if sc.IsZero() {
		return
	}
	acc := sc.Accelerator()
	if err := mygo.GlobalShortcut.Register(acc, func() { s.Summon() }); err != nil {
		fmt.Fprintf(os.Stderr, "registering shortcut %s: %v\n", acc, err)
		s.FormError = i18n.Fill(s.T().ShortcutFailed, err.Error())
		return
	}
	s.RegisteredShortcut = acc
}

func (s *State) ChangeShortcut(sc ui.KeyShortcut) {
	if sc.IsZero() {
		s.unregisterShortcut()
		s.Settings.Shortcut = ""
		s.FormError = ""
		s.save()
		s.bump()
		return
	}
	acc := sc.Accelerator()
	if acc == s.RegisteredShortcut {
		return
	}
	s.unregisterShortcut()
	if err := mygo.GlobalShortcut.Register(acc, func() { s.Summon() }); err != nil {
		// Restore previous shortcut if possible, keeping the error from the rejected one.
		s.registerSavedShortcut()
		s.FormError = i18n.Fill(s.T().ShortcutFailed, err.Error())
		prev, _ := ui.ParseKeyShortcut(s.Settings.Shortcut)
		s.syncingForm = true
		s.ShortcutSig.Set(prev)
		s.syncingForm = false
		s.bump()
		return
	}
	s.RegisteredShortcut = acc
	s.Settings.Shortcut = acc
	s.FormError = ""
	s.save()
	s.bump()
}

func (s *State) applyUnderlines() {
	if s.Settings.UnderlineMistakes && s.Trusted {
		s.Checker.Start(checkerCallbacks{
			isVisible: s.winVisible.Load,
			proofread: func(c Check) {
				s.post(func() { s.proofread(c) })
			},
			showUnderlines: func(runID uint64, lines []native.Line) {
				s.post(func() { s.Checker.Show(runID, lines) })
			},
			underlineOpened: func(target Target, fix *Fix) {
				s.post(func() { s.underlineOpened(target, fix) })
			},
			targetLocated: func(opened Ticket, found bool) {
				s.post(func() { s.targetLocated(opened, found) })
			},
			clickedOutside: func(x, y float64) {
				s.post(func() { s.clickedElsewhere(x, y) })
			},
		})
	} else {
		s.Checker.Stop()
	}
}

func (s *State) Summon() {
	if s.Capturing {
		return
	}
	if s.Win != nil && s.Win.IsVisible() {
		s.Hide()
		return
	}
	if !s.Settings.Onboarded {
		s.OpenOnboarding()
		return
	}
	s.setTrusted(native.AccessibilityTrusted())
	if !s.Trusted {
		s.OpenSettings()
		s.FormError = s.T().AccessibilityNeeded
		s.bump()
		return
	}
	s.Capturing = true
	go func() {
		copied, ok := native.CopySelection()
		s.post(func() {
			if ok {
				s.showText(Origin{Kind: OriginSelection, Selection: copied})
			} else {
				s.showText(Origin{Kind: OriginNone})
			}
		})
	}()
}

func (s *State) OpenFromMenuBar() {
	if s.Win != nil && s.Win.IsVisible() {
		s.Win.Focus()
	} else {
		s.Summon()
	}
}

func (s *State) Show() {
	if s.Win == nil {
		s.CreateWindow()
	}
	if !s.Win.IsVisible() {
		var x, y float64
		var ok bool
		if s.OverWord != nil {
			h := s.LastHeight
			if h == 0 {
				h = 220
			}
			x, y, ok = native.OverWord(*s.OverWord, panelWidth, float64(h), wordGap)
		} else {
			x, y, ok = native.TopCenterUnderPointer(panelWidth, topMargin)
		}
		if ok {
			s.Win.SetPosition(int(x), int(y))
		}
	}
	s.winVisible.Store(true)
	s.Win.Show()
	if s.OverWord == nil {
		s.Win.Focus()
	}
}

func (s *State) Hide() {
	s.OverWord = nil
	s.Stop()
	s.cancelDictation()
	s.LangPickerOpen.Set(false)
	s.StylePickerOpen.Set(false)
	s.winVisible.Store(false)
	if s.Win != nil {
		s.Win.Hide()
	}
	s.bump()
}

func (s *State) Blurred() {
	if s.Pinned || s.Page == PageOnboarding || s.Dict.Kind == DictationAsking || s.shortcutRecording {
		return
	}
	s.Hide()
}

func (s *State) showText(origin Origin) {
	text := ""
	var word *native.Rect
	switch origin.Kind {
	case OriginSelection:
		if origin.Selection != nil {
			text = origin.Selection.Text
		}
	case OriginUnderline:
		if origin.Underline != nil {
			text = origin.Underline.Text
			r := origin.Underline.Word
			word = &r
		}
	}
	s.OverWord = word
	s.Capturing = false
	s.Origin = origin
	s.Stop()
	s.Page = PageMain
	s.LangPickerOpen.Set(false)
	s.Draft.Reset(text)
	s.SourceSig.Set(text)
	s.bump()
	s.bumpAnswer()
	s.Show()
}

func (s *State) TogglePin() {
	s.Pinned = !s.Pinned
	s.bump()
}

func (s *State) ClearSource() {
	s.Draft.Source = ""
	s.SourceSig.Set("")
	s.bump()
}

func (s *State) ToggleShowChanges(on bool) {
	s.Draft.ShowChanges = on
	s.ShowChangesSig.Set(on)
	s.bumpAnswer()
}

func (s *State) KeepChange(n int, side diff.Kind) {
	if s.Draft.Keep(n, side) {
		s.bumpAnswer()
	}
}

func (s *State) CopyResult() {
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	if s.copyToClipboard != nil {
		s.copyToClipboard(text)
	}
	s.Draft.MarkCopied()
	s.bumpAnswer()
}

func (s *State) ReplaceResult() {
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	switch s.Origin.Kind {
	case OriginUnderline:
		if s.Origin.Underline != nil && s.Checker.Locate(*s.Origin.Underline) {
			return
		}
		s.Draft.Notice = s.T().TextMoved
		s.bump()
	default:
		copied := s.Origin.Selection
		s.Origin = Origin{}
		s.Hide()
		go func() {
			var clip rich.Clip
			if copied != nil {
				clip = rich.Replacement(copied.Clip, copied.Text, text, native.EditRTF)
			} else {
				clip = rich.PlainClip(text)
			}
			time.Sleep(pasteDelay)
			native.Paste(clip)
		}()
	}
}

func (s *State) targetLocated(opened Ticket, found bool) {
	if s.Origin.Kind != OriginUnderline || s.Origin.Underline == nil || s.Origin.Underline.Opened != opened {
		return
	}
	if s.Win == nil || !s.Win.IsVisible() {
		return
	}
	if !found {
		s.Draft.Notice = s.T().TextMoved
		s.bump()
		return
	}
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	if fixed, ok := s.Draft.Fixed(); ok {
		s.Checker.LearnFine(fixed)
	}
	s.Hide()
	s.Checker.Replace(text)
}

func (s *State) clickedElsewhere(x, y float64) {
	if s.Win != nil && s.Win.IsVisible() {
		s.Blurred()
	} else if !s.Capturing {
		s.Checker.Clicked(x, y)
	}
}

func (s *State) underlineOpened(target Target, fix *Fix) {
	if (s.Win != nil && s.Win.IsVisible()) || s.Capturing {
		return
	}
	tCopy := target
	s.showText(Origin{Kind: OriginUnderline, Underline: &tCopy})
	if fix != nil {
		s.Draft.Answered(prompts.Fix(), Status{
			Kind:    StatusDone,
			Text:    fix.Text,
			Changes: fix.Changes,
		})
		s.bumpAnswer()
	} else {
		s.StartAction(prompts.Fix())
	}
}

// --- LLM Actions & Streaming ---

func (s *State) StartAction(action prompts.Action) {
	s.LangPickerOpen.Set(false)
	s.Draft.Source = s.SourceSig.Get()
	t := s.T()
	if strings.TrimSpace(s.Draft.Source) == "" {
		s.Draft.Notice = t.NoText
		s.bump()
		return
	}
	s.Draft.Notice = ""
	run := s.Draft.Cancel()
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.Draft.Answered(action, Status{Kind: StatusFailed, Err: missingMsg(t, miss)})
		s.bump()
		s.bumpAnswer()
		return
	}
	ask := llm.Ask{
		System: prompts.System(action, s.Settings.Language),
		Text:   s.Draft.Source,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Draft.Running(action, run, cancel)
	s.bump()
	s.bumpAnswer()

	go func() {
		defer cancel()
		var streamed strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(delta string) {
			streamed.WriteString(delta)
			s.post(func() {
				if s.Draft.Delta(run, delta) {
					s.bumpAnswer()
				}
			})
		})
		var st Status
		if err != nil {
			var ref llm.RefusalError
			if errors.As(err, &ref) {
				st = Status{Kind: StatusFailed, Err: refusalMsg(t, ref.Kind)}
			} else if errors.Is(err, context.Canceled) {
				return
			} else {
				st = Status{Kind: StatusFailed, Err: err.Error()}
			}
		} else {
			st = Complete(action, ask.Text, streamed.String(), t.EmptyAnswer)
		}
		s.post(func() {
			s.runFinished(run, st)
		})
	}()
}

func (s *State) runFinished(run uint64, st Status) {
	if !s.Draft.Finished(run, st) {
		return
	}
	if s.Origin.Kind == OriginUnderline && s.Origin.Underline != nil &&
		s.Draft.Source == s.Origin.Underline.Text &&
		s.Draft.Answer != nil &&
		s.Draft.Answer.Action.Kind == prompts.ActionFix &&
		s.Draft.Answer.Status.Kind == StatusDone {
		s.Checker.Learn(*s.Origin.Underline, Fix{
			Text:    s.Draft.Answer.Status.Text,
			Changes: s.Draft.Answer.Status.Changes,
		})
	}
	s.bumpAnswer()
}

func (s *State) Stop() {
	s.Draft.Cancel()
	s.bumpAnswer()
}

func (s *State) proofread(c Check) {
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.Checker.Skip(c.ID)
		return
	}
	ask := llm.Ask{
		System: prompts.System(prompts.Fix(), ""),
		Text:   c.Text,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Checker.Asking(c.ID, cancel)
	go func() {
		defer cancel()
		var out strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(d string) { out.WriteString(d) })
		var fix *Fix
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				fmt.Fprintf(os.Stderr, "checking a paragraph: %v\n", err)
			}
		} else {
			st := Complete(prompts.Fix(), ask.Text, out.String(), "")
			if st.Kind == StatusDone {
				fix = &Fix{Text: st.Text, Changes: st.Changes}
			}
		}
		s.post(func() {
			s.Checker.Finished(c.ID, c.Units, fix)
		})
	}()
}

func (s *State) freshBackend(ctx context.Context, b llm.Backend) (llm.Backend, error) {
	if b.Kind != llm.BackendChatGPT || b.ChatGPT == nil || !llm.ChatGPTExpiring(b.ChatGPT) {
		return b, nil
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshedAuth != nil && s.refreshedFrom == b.ChatGPT.Refresh && !llm.ChatGPTExpiring(s.refreshedAuth) {
		b.ChatGPT = s.refreshedAuth.Clone()
		return b, nil
	}
	oldRefresh := b.ChatGPT.Refresh
	refreshed, err := llm.ChatGPTRefresh(ctx, s.HTTP, b.ChatGPT)
	if err != nil {
		return llm.Backend{}, err
	}
	s.refreshedFrom = oldRefresh
	s.refreshedAuth = refreshed.Clone()
	b.ChatGPT = refreshed
	authCopy := refreshed.Clone()
	s.post(func() {
		if s.Settings.Credentials.ChatGPT != nil && s.Settings.Credentials.ChatGPT.Refresh == oldRefresh {
			s.Settings.Credentials.ChatGPT = authCopy
			s.save()
		}
	})
	return b, nil
}

func (s *State) streamWithRefresh(ctx context.Context, b llm.Backend, ask llm.Ask, onDelta func(string)) error {
	b, err := s.freshBackend(ctx, b)
	if err != nil {
		return err
	}
	return b.Stream(ctx, s.HTTP, ask, onDelta)
}

func (s *State) SetLanguage(lang string) {
	s.LangPickerOpen.Set(false)
	s.Settings.Language = lang
	s.save()
	s.bump()
	s.StartAction(prompts.Translate())
}

func (s *State) ToggleFavourite(lang string) {
	s.Settings.ToggleFavourite(lang)
	s.save()
	s.bump()
}

func (s *State) SetStyle(st prompts.Style) {
	s.Settings.RewriteStyle = st
	s.save()
	s.bump()
	s.StartAction(prompts.Rewrite(st))
}

// --- Dictation ---

func (s *State) Dictate() {
	switch s.Dict.Kind {
	case DictationListening:
		s.stopDictation()
	case DictationAsking, DictationWriting:
		return
	default:
		tk := NewTicket()
		s.Dict = DictationState{Kind: DictationAsking, Ticket: tk}
		s.Draft.Notice = ""
		s.bump()
		s.bumpDict()
		native.AuthorizeDictation(func(prob native.DictationProblem) {
			s.post(func() { s.dictationAuthorized(tk, prob) })
		})
	}
}

func (s *State) dictationAuthorized(tk Ticket, prob native.DictationProblem) {
	if s.Dict.Kind != DictationAsking || s.Dict.Ticket != tk {
		return
	}
	if prob != native.DictationOK {
		s.Dict = DictationState{}
		s.Draft.Notice = s.dictationProblemText(prob, "")
		s.bump()
		s.bumpDict()
		return
	}
	stopCh := make(chan struct{})
	s.Dict = DictationState{
		Kind:      DictationListening,
		Ticket:    tk,
		StartedAt: time.Now(),
		Levels:    make([]float32, levelsKept),
		TimerStop: stopCh,
	}
	prob = native.StartDictation(&native.DictationHandler{
		OnWords: func(text string, pause bool) {
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				s.Dict.Words = s.Dict.Transcript.Take(text, pause)
			})
		},
		OnLevel: func(level float32) {
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				copy(s.Dict.Levels, s.Dict.Levels[1:])
				s.Dict.Levels[len(s.Dict.Levels)-1] = level
				s.bumpDict()
			})
		},
		OnDone: func() {
			s.post(func() { s.finishDictation(tk) })
		},
		OnError: func(msg string) {
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				s.cancelDictation()
				s.Draft.Notice = s.dictationProblemText(native.DictationFailed, msg)
				s.bump()
			})
		},
	})
	if prob != native.DictationOK {
		close(stopCh)
		s.Dict = DictationState{}
		s.Draft.Notice = s.dictationProblemText(prob, "")
		s.bump()
		s.bumpDict()
		return
	}
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				s.post(func() {
					if s.Dict.Kind == DictationListening && s.Dict.Ticket == tk {
						s.bumpDict()
					}
				})
			}
		}
	}()
	s.bump()
	s.bumpDict()
}

func (s *State) stopDictationTimers() {
	if s.Dict.TimerStop != nil {
		close(s.Dict.TimerStop)
		s.Dict.TimerStop = nil
	}
	if s.Dict.StopTimer != nil {
		s.Dict.StopTimer.Stop()
		s.Dict.StopTimer = nil
	}
}

func (s *State) stopDictation() {
	if s.Dict.Kind != DictationListening || s.Dict.Stopping {
		return
	}
	tk := s.Dict.Ticket
	s.Dict.Stopping = true
	s.stopDictationTimers()
	s.Dict.Took = time.Since(s.Dict.StartedAt)
	// Fallback timeout in case SFSpeechRecognizer never emits isFinal.
	s.Dict.StopTimer = time.AfterFunc(1500*time.Millisecond, func() {
		s.post(func() { s.finishDictation(tk) })
	})
	s.bump()
	s.bumpDict()
	native.StopDictation()
}

func (s *State) finishDictation(tk Ticket) {
	if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
		return
	}
	s.stopDictationTimers()
	took := s.Dict.Took
	if took == 0 {
		took = time.Since(s.Dict.StartedAt)
	}
	words := strings.TrimSpace(s.Dict.Words)
	levels := s.Dict.Levels
	if words == "" {
		s.Dict = DictationState{}
		s.bump()
		s.bumpDict()
		return
	}
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.appendDictated(words)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Dict = DictationState{
		Kind:      DictationWriting,
		Ticket:    tk,
		Took:      took,
		Levels:    levels,
		WriteStop: cancel,
	}
	s.bump()
	s.bumpDict()

	ask := llm.Ask{
		System: prompts.Dictation(),
		Text:   words,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	go func() {
		defer cancel()
		var out strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(d string) { out.WriteString(d) })
		finalText := strings.TrimSpace(out.String())
		if err != nil || finalText == "" {
			finalText = words
		}
		s.post(func() {
			if s.Dict.Kind != DictationWriting || s.Dict.Ticket != tk {
				return
			}
			s.appendDictated(finalText)
		})
	}()
}

func (s *State) appendDictated(text string) {
	s.Dict = DictationState{}
	joined := dictation.Join(s.SourceSig.Get(), text)
	s.Draft.Source = joined
	s.SourceSig.Set(joined)
	s.bump()
	s.bumpDict()
}

func (s *State) cancelDictation() {
	s.stopDictationTimers()
	if s.Dict.WriteStop != nil {
		s.Dict.WriteStop()
		s.Dict.WriteStop = nil
	}
	if s.Dict.Kind == DictationListening {
		native.CancelDictation()
	}
	s.Dict = DictationState{}
	s.bumpDict()
}

func (s *State) dictationProblemText(prob native.DictationProblem, msg string) string {
	t := s.T()
	switch prob {
	case native.DictationSpeechOff:
		return t.SpeechOff
	case native.DictationMicrophoneOff:
		return t.MicrophoneOff
	case native.DictationUnavailable:
		return t.SpeechUnavailable
	default:
		if msg != "" {
			return i18n.Fill(t.DictationFailed, msg)
		}
		return t.SpeechUnavailable
	}
}

// --- Settings & Onboarding Actions ---

func (s *State) OpenSettings() {
	s.setTrusted(native.AccessibilityTrusted())
	s.OnDeviceStat = s.OnDevice.Availability()
	s.syncingForm = true
	s.AtLoginSig.Set(loginitem.Enabled())
	s.ProviderIdx.Set(providerIndex(s.Settings.Provider))
	s.AppearanceIdx.Set(appearanceIndex(s.Settings.Appearance))
	s.ReasoningSig.Set(s.Settings.ReasoningEnabled)
	s.MenuBarSig.Set(s.Settings.MenuBar)
	s.UnderlineSig.Set(s.Settings.UnderlineMistakes)
	s.APIBaseSig.Set(s.Settings.APIBase)
	s.APIKeySig.Set(s.Settings.Credentials.APIKey)
	if sc, err := ui.ParseKeyShortcut(s.Settings.Shortcut); err == nil {
		s.ShortcutSig.Set(sc)
	}
	s.syncingForm = false

	if s.Update.Kind == UpdateLatest {
		s.Update = UpdateState{Kind: UpdateIdle}
	}
	s.LangPickerOpen.Set(false)
	s.StylePickerOpen.Set(false)
	s.Page = PageSettings
	if s.Models.Kind == ModelsIdle {
		s.LoadModels()
	}
	s.bump()
	s.Show()
}

func (s *State) Back() {
	s.Page = PageMain
	s.FormError = ""
	s.bump()
}

func (s *State) OpenOnboarding() {
	s.setTrusted(native.AccessibilityTrusted())
	s.OnDeviceStat = s.OnDevice.Availability()
	if s.Page != PageOnboarding {
		s.Page = PageOnboarding
		s.Step = StepWelcome
	}
	s.bump()
	s.Show()
}

func (s *State) OnboardingNext() {
	if s.Step < StepDone {
		s.Step++
		s.bump()
	}
}

func (s *State) OnboardingBack() {
	if s.Step > StepWelcome {
		s.Step--
		s.bump()
	}
}

func (s *State) FinishOnboarding() {
	s.endOnboarding()
	s.Hide()
}

func (s *State) TrySample() {
	s.endOnboarding()
	sample := s.T().Sample
	s.Draft.Reset(sample)
	s.SourceSig.Set(sample)
	s.bump()
	s.bumpAnswer()
}

func (s *State) endOnboarding() {
	s.Settings.Onboarded = true
	s.save()
	s.Page = PageMain
}

func (s *State) SetProvider(p settings.Provider) {
	if s.Settings.Provider == p {
		return
	}
	s.Settings.Provider = p
	s.ProviderIdx.Set(providerIndex(p))
	s.cancelModels()
	s.Checker.Forget()
	s.save()
	s.LoadModels()
	s.bump()
}

func (s *State) SetReasoning(on bool) {
	if s.syncingForm || s.Settings.ReasoningEnabled == on {
		return
	}
	s.Settings.ReasoningEnabled = on
	s.save()
}

func (s *State) SetAppearance(a settings.Appearance) {
	if s.Settings.Appearance == a {
		return
	}
	s.Settings.Appearance = a
	s.AppearanceIdx.Set(appearanceIndex(a))
	s.applyAppearance()
	s.save()
	s.bump()
}

func (s *State) PickAppLanguage(name string) {
	var picked *string
	for _, l := range i18n.All {
		if l.NativeName() == name {
			v := string(l)
			picked = &v
			break
		}
	}
	s.Settings.AppLanguage = picked
	s.refreshTrayMenu()
	s.save()
	s.bump()
}

func (s *State) APIEdited() {
	if s.syncingForm {
		return
	}
	base := strings.TrimSpace(s.APIBaseSig.Get())
	if s.Settings.APIBase != base {
		s.Settings.APIBase = base
		s.Checker.Forget()
	}
	s.Settings.Credentials.APIKey = strings.TrimSpace(s.APIKeySig.Get())
	s.cancelModels()
	s.save()
}

func (s *State) PickModel(model string) {
	if s.Settings.SetModel(model) {
		s.Checker.Forget()
		s.save()
		s.bump()
	}
}

func (s *State) cancelModels() {
	if s.Models.Cancel != nil {
		s.Models.Cancel()
	}
	s.Models = ModelsState{Kind: ModelsIdle}
}

func (s *State) LoadModels() {
	if _, ok := s.Settings.Model(); !ok {
		return
	}
	backend, miss := llm.BackendOf(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		return
	}
	s.cancelModels()
	tk := NewTicket()
	ctx, cancel := context.WithCancel(context.Background())
	s.Models = ModelsState{Kind: ModelsLoading, Ticket: tk, Cancel: cancel}
	s.bump()

	go func() {
		defer cancel()
		b, err := s.freshBackend(ctx, backend)
		var list []string
		if err == nil {
			list, err = b.Models(ctx, s.HTTP)
		}
		s.post(func() {
			if s.Models.Kind != ModelsLoading || s.Models.Ticket != tk {
				return
			}
			if err != nil {
				s.Models = ModelsState{
					Kind: ModelsFailed,
					Err:  i18n.Fill(s.T().ListModelsFailed, err.Error()),
				}
			} else if len(list) == 0 {
				s.Models = ModelsState{Kind: ModelsFailed, Err: s.T().NoModels}
			} else {
				s.Models = ModelsState{Kind: ModelsReady, List: list}
			}
			s.bump()
		})
	}()
}

func (s *State) SignIn() {
	if s.Login.Cancel != nil {
		s.Login.Cancel()
	}
	tk := NewTicket()
	ctx, cancel := context.WithCancel(context.Background())
	s.Login = LoginState{Kind: LoginWaiting, Ticket: tk, Cancel: cancel}
	s.bump()
	s.Hide()

	go func() {
		defer cancel()
		auth, err := llm.ChatGPTLogin(ctx, s.HTTP, native.OpenURL)
		s.post(func() {
			if s.Login.Kind != LoginWaiting || s.Login.Ticket != tk {
				return
			}
			if err != nil {
				s.Login = LoginState{Kind: LoginFailed, Err: err.Error()}
			} else {
				s.Login = LoginState{Kind: LoginIdle}
				s.Settings.Credentials.ChatGPT = auth
				s.save()
				s.LoadModels()
			}
			if s.Page == PageOnboarding {
				s.bump()
				s.Show()
			} else {
				s.OpenSettings()
			}
		})
	}()
}

func (s *State) CancelSignIn() {
	if s.Login.Cancel != nil {
		s.Login.Cancel()
	}
	s.Login = LoginState{Kind: LoginIdle}
	s.bump()
}

func (s *State) SignOut() {
	s.Settings.Credentials.ChatGPT = nil
	s.cancelModels()
	s.save()
	s.bump()
}

func (s *State) ToggleAtLogin(on bool) {
	if s.syncingForm {
		return
	}
	var err error
	if on {
		err = loginitem.Enable()
	} else {
		err = loginitem.Disable()
	}
	if err != nil {
		s.FormError = err.Error()
		s.syncingForm = true
		s.AtLoginSig.Set(loginitem.Enabled())
		s.syncingForm = false
	} else {
		s.FormError = ""
	}
	s.bump()
}

func (s *State) ToggleMenuBar(on bool) {
	if s.syncingForm || s.Settings.MenuBar == on {
		return
	}
	s.Settings.MenuBar = on
	s.applyMenuBar()
	s.save()
	s.bump()
}

func (s *State) ToggleUnderlines(on bool) {
	if s.syncingForm || s.Settings.UnderlineMistakes == on {
		return
	}
	s.Settings.UnderlineMistakes = on
	s.applyUnderlines()
	s.save()
	s.bump()
}

func (s *State) AllowAccessibility() {
	s.AskedAccess = true
	if native.RequestAccessibility() {
		s.setTrusted(true)
	} else {
		native.OpenAccessibilitySettings()
	}
	s.bump()
}

func (s *State) RecheckAccessibility() {
	s.setTrusted(native.AccessibilityTrusted())
	s.bump()
}

func (s *State) setTrusted(trusted bool) {
	was := s.Trusted
	s.Trusted = trusted
	if trusted && s.FormError == s.T().AccessibilityNeeded {
		s.FormError = ""
	}
	if trusted != was {
		s.applyUnderlines()
	}
}

func (s *State) OpenAppleIntelligence() {
	native.OpenURL(appleIntelligenceURL)
}

func (s *State) CheckUpdate() {
	if s.Update.Kind == UpdateChecking || s.Update.Kind == UpdateInstalling {
		return
	}
	s.Update = UpdateState{Kind: UpdateChecking}
	s.bump()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		ver, ok, err := update.Available(ctx, s.HTTP)
		s.post(func() {
			switch {
			case err != nil:
				s.Update = UpdateState{Kind: UpdateFailed, Err: i18n.Fill(s.T().CheckFailed, err.Error())}
			case ok:
				s.Update = UpdateState{Kind: UpdateAvailable, Version: ver}
			default:
				s.Update = UpdateState{Kind: UpdateLatest}
			}
			s.bump()
		})
	}()
}

func (s *State) InstallUpdate() {
	if s.Update.Kind != UpdateAvailable {
		return
	}
	ver := s.Update.Version
	s.Update = UpdateState{Kind: UpdateInstalling, Version: ver}
	s.bump()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		appPath, err := update.Install(ctx, s.HTTP, ver, native.ExchangePaths)
		s.post(func() {
			if err != nil {
				s.Update = UpdateState{Kind: UpdateFailed, Err: i18n.Fill(s.T().UpdateFailed, err.Error())}
				s.bump()
				return
			}
			if err := update.Relaunch(appPath); err != nil {
				s.Update = UpdateState{Kind: UpdateFailed, Err: i18n.Fill(s.T().UpdateFailed, err.Error())}
				s.bump()
				return
			}
			s.quitApp()
		})
	}()
}

func (s *State) save() {
	s.Saver.Save(s.Settings)
}

func (s *State) report(msg string) {
	if s.Page == PageSettings {
		s.FormError = msg
	} else {
		s.Draft.Notice = msg
	}
	s.bump()
}

func (s *State) Quitting() {
	s.quitting = true
	s.Draft.Cancel()
	s.cancelModels()
	s.CancelSignIn()
	s.cancelDictation()
	s.Checker.Quit()
	s.unregisterShortcut()
	if err := s.Saver.Flush(); err != nil {
		fmt.Fprintf(os.Stderr, "saving the settings: %v\n", err)
	}
	native.KeepPasteboard()
}

func providerIndex(p settings.Provider) int {
	return max(slices.Index(settings.AllProviders[:], p), 0)
}

func appearanceIndex(a settings.Appearance) int {
	return max(slices.Index(settings.AllAppearances[:], a), 0)
}
