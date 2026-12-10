package ui

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/loginitem"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/settings"
	"github.com/iyazerski/fettle/internal/update"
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

// --- Settings & Onboarding Actions ---

func (s *State) OpenSettings() {
	s.setTrusted(native.AccessibilityTrusted())
	s.OnDeviceStat = s.OnDevice.Availability()
	s.syncingForm = true
	s.AtLoginSig.Set(loginitem.Enabled())
	s.ProviderIdx.Set(providerIndex(s.Settings.Provider))
	s.AppearanceIdx.Set(appearanceIndex(s.Settings.Appearance))
	s.ReasoningSig.Set(s.Settings.ReasoningEnabled)
	s.FixRephraseSig.Set(s.Settings.FixRephrase)
	s.FixInstructionsSig.Set(s.Settings.FixInstructions)
	s.VocabInputSig.Set("")
	s.VocabFilterSig.Set("")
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

func (s *State) OpenSettingsTab(tab SettingsTab) {
	s.SettingsTab = tab
	s.OpenSettings()
}

func (s *State) SelectSettingsTab(tab SettingsTab) {
	if s.SettingsTab == tab {
		return
	}
	s.SettingsTab = tab
	s.FormError = ""
	s.bump()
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
				s.OpenSettingsTab(SettingsModel)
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

func (s *State) ToggleFixRephrase(on bool) {
	if s.syncingForm || s.Settings.FixRephrase == on {
		return
	}
	s.Settings.FixRephrase = on
	s.Checker.Forget()
	s.save()
	s.bump()
}

func (s *State) FixInstructionsEdited() {
	if s.syncingForm {
		return
	}
	next := s.FixInstructionsSig.Peek()
	if s.Settings.FixInstructions == next {
		return
	}
	s.Settings.FixInstructions = next
	s.Checker.Forget()
	s.save()
}

func (s *State) AddVocabulary() {
	raw := s.VocabInputSig.Peek()
	if strings.TrimSpace(raw) == "" {
		return
	}
	s.VocabInputSig.Set("")
	if s.Settings.AddVocabulary(raw) {
		s.Checker.Forget()
		s.save()
		s.bump()
	}
}

func (s *State) RemoveVocabulary(word string) {
	if s.Settings.RemoveVocabulary(word) {
		s.Checker.Forget()
		s.save()
		s.bump()
	}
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
