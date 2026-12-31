package ui

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/dictation"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/loginitem"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/settings"
)

const (
	panelWidth    = 560
	settingsWidth = 640
	panelMinWidth = 480
	panelMinH     = 140
	settingsMinH  = 440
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

type SettingsTab uint8

const (
	SettingsWriting SettingsTab = iota
	SettingsVocabulary
	SettingsModel
	SettingsGeneral
	SettingsAbout
)

type OnboardingStep int

const (
	StepWelcome OnboardingStep = iota
	StepModel
	StepAccess
	StepDone
)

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

type pickerKind uint8

const (
	pickerNone pickerKind = iota
	pickerLanguage
	pickerStyle
)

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

	Page        PageKind
	SettingsTab SettingsTab
	Step        OnboardingStep
	Draft       Draft
	Dict        DictationState
	speech      speechState
	Models      ModelsState
	Login       LoginState
	Update      UpdateState
	FormError   string

	RegisteredShortcut string
	Capturing          bool
	OverWord           *native.Rect
	Origin             Origin
	LastWidth          int
	LastHeight         int

	// Reactive signals driving MyGo UI bindings.
	SourceSig          *ui.Signal[string]
	ShowChangesSig     *ui.Signal[bool]
	APIBaseSig         *ui.Signal[string]
	APIKeySig          *ui.Signal[string]
	ShortcutSig        *ui.Signal[ui.KeyShortcut]
	ProviderIdx        *ui.Signal[int]
	AppearanceIdx      *ui.Signal[int]
	ReasoningSig       *ui.Signal[bool]
	FixRephraseSig     *ui.Signal[bool]
	FixInstructionsSig *ui.Signal[string]
	VocabInputSig      *ui.Signal[string]
	VocabFilterSig     *ui.Signal[string]
	AtLoginSig         *ui.Signal[bool]
	MenuBarSig         *ui.Signal[bool]
	UnderlineSig       *ui.Signal[bool]
	DictationSig       *ui.Signal[bool]
	DictationNote      *ui.Signal[bool]
	DarkSig            *ui.Signal[bool]
	Tick               *ui.Signal[int]
	AnswerTick         *ui.Signal[int]
	DictTick           *ui.Signal[int]

	pickerKind        pickerKind
	pickerWin         *mygo.Window
	shortcutRecording bool
	quitting          bool
	placing           int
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
		HTTP:               llm.NewHTTPClient(),
		OnDevice:           onDevice,
		Settings:           cfg,
		SettingsPath:       cfgPath,
		SystemLocale:       sysLoc,
		OnDeviceStat:       onDevice.Availability(),
		Trusted:            native.AccessibilityTrusted(),
		Page:               PageMain,
		SettingsTab:        SettingsWriting,
		Step:               StepWelcome,
		SourceSig:          ui.NewSignal(""),
		ShowChangesSig:     ui.NewSignal(true),
		APIBaseSig:         ui.NewSignal(cfg.APIBase),
		APIKeySig:          ui.NewSignal(cfg.Credentials.APIKey),
		ShortcutSig:        ui.NewSignal(sc),
		ProviderIdx:        ui.NewSignal(providerIndex(cfg.Provider)),
		AppearanceIdx:      ui.NewSignal(appearanceIndex(cfg.Appearance)),
		ReasoningSig:       ui.NewSignal(cfg.ReasoningEnabled),
		FixRephraseSig:     ui.NewSignal(cfg.FixRephrase),
		FixInstructionsSig: ui.NewSignal(cfg.FixInstructions),
		VocabInputSig:      ui.NewSignal(""),
		VocabFilterSig:     ui.NewSignal(""),
		AtLoginSig:         ui.NewSignal(loginitem.Enabled()),
		MenuBarSig:         ui.NewSignal(cfg.MenuBar),
		UnderlineSig:       ui.NewSignal(cfg.UnderlineMistakes),
		DictationSig:       ui.NewSignal(cfg.DictationEnabled),
		DictationNote:      ui.NewSignal(false),
		speech:             speechState{client: &dictation.Client{Dir: filepath.Join(filepath.Dir(cfgPath), "tinyasr")}, supported: native.DictationSupported()},
		DarkSig:            ui.NewSignal(false),
		Tick:               ui.NewSignal(0),
		AnswerTick:         ui.NewSignal(0),
		DictTick:           ui.NewSignal(0),
		onMain:             mygo.RunOnMain,
		copyToClipboard:    func(text string) { mygo.Clipboard.WriteText(text) },
		quitApp:            mygo.App.Quit,
	}
	s.Saver = NewSaver(cfg, cfgPath, func(err error) {
		s.post(func() {
			s.report(i18n.Fill(s.T().SaveFailed, err.Error()))
		})
	})
	return s
}

func (s *State) post(fn func()) {
	s.onMain(func() {
		if !s.quitting {
			fn()
		}
	})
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
	if s.Settings.DictationEnabled {
		s.prepareSpeech()
	}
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
	initW := s.windowWidth()
	initH := 220
	if s.Page == PageSettings {
		initH = settingsMinH
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:         appinfo.Name(),
		Width:         initW,
		Height:        initH,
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
	// Programmatic SetPosition/SetContentSize/SetContentBounds also fire
	// windowDidMove: on macOS; only a user drag should detach from the word.
	w.OnMove(func() {
		if s.placing == 0 {
			s.OverWord = nil
		}
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		e.PreventDefault()
		s.Hide()
	})
	s.Win = w
	return w
}

func (s *State) place(fn func()) {
	s.placing++
	defer func() { s.placing-- }()
	fn()
}

func (s *State) windowWidth() int {
	if s.Page == PageSettings {
		return settingsWidth
	}
	return panelWidth
}

func (s *State) resizeToContent(h int) {
	if s.Win == nil {
		return
	}
	w := s.windowWidth()
	clamped := max(panelMinH, min(panelMaxH, h))
	if clamped == s.LastHeight && w == s.LastWidth {
		return
	}
	s.LastHeight = clamped
	s.LastWidth = w
	s.place(func() {
		if s.OverWord != nil {
			if x, y, ok := native.OverWord(*s.OverWord, float64(w), float64(clamped), wordGap); ok {
				s.Win.SetContentBounds(mygo.Rectangle{
					X:      int(x),
					Y:      int(y),
					Width:  w,
					Height: clamped,
				})
				return
			}
		}
		s.Win.SetContentSize(w, clamped)
	})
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
	if s.Tray == nil {
		if !s.Settings.MenuBar {
			return
		}
		tr, err := mygo.NewTray(mygo.TrayOptions{
			ID:             appinfo.BundleID(),
			Icon:           trayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        appinfo.Name(),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "creating tray icon: %v\n", err)
			return
		}
		s.Tray = tr
		s.refreshTrayMenu()
	}
	s.Tray.SetVisible(s.Settings.MenuBar)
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
		s.ShortcutSig.Set(prev)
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
			underlineOpened: func(clickID uint64, target Target, fix *Fix) {
				s.post(func() {
					if clickID == s.Checker.clickID {
						s.underlineOpened(target, fix)
					}
				})
			},
			targetLocated: func(opened Ticket, found bool) {
				s.post(func() { s.targetLocated(opened, found) })
			},
			clickedOutside: func(line *native.Line) {
				s.post(func() { s.clickedElsewhere(line) })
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
		s.OpenSettingsTab(SettingsGeneral)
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
	s.place(func() {
		if !s.Win.IsVisible() {
			w := float64(s.windowWidth())
			var x, y float64
			var ok bool
			if s.OverWord != nil {
				h := s.LastHeight
				if h == 0 {
					h = 220
				}
				x, y, ok = native.OverWord(*s.OverWord, w, float64(h), wordGap)
			} else {
				x, y, ok = native.TopCenterUnderPointer(w, topMargin)
			}
			if ok {
				s.Win.SetPosition(int(x), int(y))
			}
		}
		s.winVisible.Store(true)
		if s.OverWord != nil {
			// Keep the editor key so a second click can select the word.
			s.Win.ShowInactive()
		} else {
			s.Win.Show()
			s.Win.Focus()
		}
	})
}

func (s *State) Hide() {
	s.OverWord = nil
	s.Stop()
	s.cancelDictation()
	s.closePicker()
	s.winVisible.Store(false)
	if s.Win != nil {
		s.Win.Hide()
	}
	s.bump()
}

func (s *State) Blurred() {
	if s.Pinned || s.Page == PageOnboarding || s.Dict.Kind == DictationAsking || s.shortcutRecording || s.pickerWin != nil {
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
	s.cancelDictation()
	s.Stop()
	s.Page = PageMain
	s.closePicker()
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
	s.closePicker()
	s.Draft.Cancel()
	s.cancelModels()
	s.CancelSignIn()
	s.stopSpeech()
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
