package ui

import (
	"context"
	"path/filepath"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/prompts"
	"github.com/iyazerski/fettle/internal/settings"
)

type fakeOnDevice struct {
	avail llm.Availability
	reply string
}

func (f fakeOnDevice) Availability() llm.Availability { return f.avail }

func (f fakeOnDevice) Stream(_ context.Context, _, _ string, onDelta func(string)) error {
	if f.reply != "" {
		onDelta(f.reply)
	}
	return nil
}

func newTestState(t *testing.T) *State {
	t.Helper()
	cfg := settings.Default()
	cfg.Onboarded = true
	st := NewState(cfg, filepath.Join(t.TempDir(), "settings.json"), fakeOnDevice{
		avail: llm.AvailabilityReady,
		reply: "This is a fixed sentence.",
	})
	st.onMain = func(fn func()) { fn() }
	st.copyToClipboard = func(string) {}
	st.quitApp = func() {}
	return st
}

func TestMainViewAndClickableDiff(t *testing.T) {
	st := newTestState(t)
	st.Draft.Source = "Ths is a fixd sentence."
	st.SourceSig.Set(st.Draft.Source)
	st.Draft.Answered(prompts.Fix(), Complete(
		prompts.Fix(),
		st.Draft.Source,
		"This is a fixed sentence.",
		st.T().EmptyAnswer,
	))

	tester := mygoui.NewTester(st.View, 560, 480)
	t.Cleanup(tester.Close)
	tester.Frame()

	if _, ok := tester.Find("Fix"); !ok {
		t.Fatal("expected Fix button")
	}
	if _, ok := tester.Find("Replace"); !ok {
		t.Fatal("expected Replace button")
	}

	// Keep original on change 0 ("Ths") -> result keeps "Ths" and keeps "fixed".
	st.KeepChange(0, diff.Removed)
	res, ok := st.Draft.Result()
	if !ok || res != "Ths is a fixed sentence." {
		t.Fatalf("after KeepChange(0, Removed): %q (ok=%v)", res, ok)
	}
	tester.Frame()
}

func TestSettingsAndOnboardingViewsRender(t *testing.T) {
	st := newTestState(t)
	// Start at the small initial main-panel viewport (560×220) to verify
	// Settings expands past 220px rather than being clipped to the main size.
	tester := mygoui.NewTester(st.View, panelWidth, 220)
	t.Cleanup(tester.Close)

	st.Page = PageSettings
	for _, tab := range []SettingsTab{
		SettingsWriting,
		SettingsVocabulary,
		SettingsModel,
		SettingsGeneral,
		SettingsAbout,
	} {
		st.SelectSettingsTab(tab)
		tester.Frame()
	}
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatal("expected Settings header")
	}
	about, ok := tester.Find("About")
	if !ok {
		t.Fatal("expected About sidebar item")
	}
	if about.Y < 300 {
		t.Fatalf("settings layout was squashed to initial window height: About Y=%v", about.Y)
	}

	// Verify vocabulary add/remove and rephrase toggle update state cleanly.
	st.SelectSettingsTab(SettingsVocabulary)
	st.VocabInputSig.Set("Fettle, mygo")
	st.AddVocabulary()
	tester.Frame()
	if _, ok := tester.Find("Fettle"); !ok {
		t.Fatal("expected added vocabulary word Fettle")
	}
	st.RemoveVocabulary("Fettle")
	tester.Frame()
	if len(st.Settings.CustomVocabulary) != 1 || st.Settings.CustomVocabulary[0] != "mygo" {
		t.Fatalf("unexpected custom vocabulary: %v", st.Settings.CustomVocabulary)
	}

	st.ToggleFixRephrase(false)
	if st.Settings.FixRephrase {
		t.Fatal("expected FixRephrase to be false")
	}

	st.Page = PageOnboarding
	for _, step := range allSteps {
		st.Step = step
		st.bump()
		tester.Frame()
	}
}

func TestPickerViewsRenderAndUpdateState(t *testing.T) {
	st := newTestState(t)
	st.Settings.Language = "English"
	st.Settings.FavouriteLanguages = []string{"English"}
	st.Settings.RewriteStyle = prompts.StyleFormal

	langTester := mygoui.NewTester(func() {
		st.pickerView(st.languageListView)
	}, 240, languagesMaxH+10)
	t.Cleanup(langTester.Close)
	langTester.Frame()

	if _, ok := langTester.Find("English"); !ok {
		t.Fatal("expected English in language picker")
	}
	if _, ok := langTester.Find("Polish"); !ok {
		t.Fatal("expected Polish in language picker")
	}

	st.ToggleFavourite("Polish")
	langTester.Frame()
	if !st.Settings.IsFavourite("Polish") {
		t.Fatal("expected Polish to be marked favourite")
	}

	styleTester := mygoui.NewTester(func() {
		st.pickerView(st.styleListView)
	}, 200, 240)
	t.Cleanup(styleTester.Close)
	styleTester.Frame()

	if _, ok := styleTester.Find("Formal"); !ok {
		t.Fatal("expected Formal in style picker")
	}
	if _, ok := styleTester.Find("Clearer"); !ok {
		t.Fatal("expected Clearer in style picker")
	}

	st.SetStyle(prompts.StyleClearer)
	styleTester.Frame()
	if st.Settings.RewriteStyle != prompts.StyleClearer {
		t.Fatalf("expected rewrite style clearer, got %q", st.Settings.RewriteStyle)
	}
}
