package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	t.Cleanup(func() {
		st.Draft.Cancel()
		if err := st.Saver.Flush(); err != nil {
			t.Error(err)
		}
	})
	return st
}

func TestFlushDoesNotWaitForUIOnSaveError(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	cfg := settings.Default()
	saver := NewSaver(cfg, t.TempDir(), func(error) { <-release })
	saver.Save(cfg)
	done := make(chan error, 1)
	go func() { done <- saver.Flush() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("saved settings over a directory")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("flush blocked on the UI")
	}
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

	if err := tester.Click(st.T().ShowChanges); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasExactText("This is a fixed sentence.") {
		t.Fatal("turning off Show changes did not show the plain result")
	}
	if err := tester.Click(st.T().ShowChanges); err != nil {
		t.Fatal(err)
	}
	tester.Frame()

	buttons := make(map[string]mygoui.Point)
	for _, node := range tester.Access().Nodes {
		if node.Role == mygoui.RoleButton {
			b := node.Bounds
			buttons[node.Label] = mygoui.Point{X: float32(b.X + b.W/2), Y: float32(b.Y + b.H/2)}
		}
	}
	for _, word := range []string{"Ths", "This", "fixd"} {
		if _, ok := buttons[word]; !ok {
			t.Fatalf("expected %q to be accessible as a button", word)
		}
	}
	tester.Drag(buttons["Ths"], buttons["fixd"])
	tester.Key(mygoui.Cmd, mygoui.KeyC)
	if got := tester.Clipboard(); !strings.Contains(got, "is a") {
		t.Fatalf("dragging from a correction copied %q", got)
	}
	if got, _ := st.Draft.Result(); got != "This is a fixed sentence." {
		t.Fatalf("dragging accepted a correction: %q", got)
	}

	tester.ClickAt(buttons["Ths"])
	res, ok := st.Draft.Result()
	if !ok || res != "Ths is a fixed sentence." {
		t.Fatalf("after clicking the original word: %q (ok=%v)", res, ok)
	}
	tester.Frame()
}

func TestSettingsAndOnboardingViewsRender(t *testing.T) {
	st := newTestState(t)
	st.Page = PageSettings
	// Start at the small initial main-panel viewport (560×220) to verify
	// Settings expands past 220px rather than being clipped to the main size.
	tester := mygoui.NewTester(st.View, panelWidth, 220)
	t.Cleanup(tester.Close)

	for _, tab := range []SettingsTab{
		SettingsWriting,
		SettingsVocabulary,
		SettingsModel,
		SettingsGeneral,
		SettingsAbout,
	} {
		st.SelectSettingsTab(tab)
		tester.Frame()
		if _, ok := tester.Find(st.T().Quit); !ok {
			t.Fatalf("missing Quit on settings tab %v", tab)
		}
		if _, ok := tester.Find(st.T().CheckUpdates); ok != (tab == SettingsAbout) {
			t.Fatalf("unexpected update button visibility on settings tab %v", tab)
		}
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

	// Verify vocabulary add/remove.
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

	st.Page = PageOnboarding
	for _, step := range allSteps {
		st.Step = step
		st.bump()
		tester.Frame()
	}
}

func TestDisabledDictationShowsNoteWithoutMovingTheMic(t *testing.T) {
	st := newTestState(t)
	st.speech.supported = true
	st.SourceSig.Set("Keep this.")
	tester := mygoui.NewTester(st.View, panelWidth, 170)
	t.Cleanup(tester.Close)
	tester.Frame()
	mic, ok := tester.Find(st.T().Dictate)
	if !ok || st.Settings.DictationEnabled {
		t.Fatal("expected the mic with dictation off by default")
	}
	if err := tester.Click(st.T().Dictate); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	note, ok := tester.Find(st.T().EnableDictation)
	if !ok || note.Y+note.H > mic.Y || !tester.HasExactText(st.T().OpenSettings) {
		t.Fatalf("missing setup popover above the mic: note=%v mic=%v", note, mic)
	}
	if moved, _ := tester.Find(st.T().Dictate); mic != moved || st.Dict.Kind != DictationNone || st.SourceSig.Peek() != "Keep this." {
		t.Fatal("opening the note changed the editor or started dictation")
	}
	tester.Key(0, mygoui.KeyEscape)
	tester.Frame()
	if tester.HasExactText(st.T().EnableDictation) {
		t.Fatal("Escape didn't dismiss the note")
	}
}

func TestDictationSetupFailureCanBeDisabled(t *testing.T) {
	st := newTestState(t)
	st.speech.supported = true
	st.speech.client.Dir = filepath.Join(os.DevNull, "tinyasr")
	posts := make(chan func())
	st.onMain = func(fn func()) {
		done := make(chan struct{})
		posts <- func() { fn(); close(done) }
		<-done
	}
	st.Page = PageSettings
	st.SelectSettingsTab(SettingsGeneral)
	tester := mygoui.NewTester(st.View, settingsWidth, settingsMinH)
	t.Cleanup(tester.Close)
	tester.Frame()
	if err := tester.Click(st.T().Dictation); err != nil {
		t.Fatal(err)
	}
	select {
	case fn := <-posts:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no setup result")
	}
	tester.Frame()
	if !tester.HasExactText(st.T().DictationSetupErr) {
		t.Fatal("expected setup help instead of a raw error")
	}
	if err := tester.Click(st.T().Dictation); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.Settings.DictationEnabled || !tester.HasExactText(st.T().DictationHint) {
		t.Fatal("expected the opt-in hint again")
	}
}

func TestSettingsSwitchesPersist(t *testing.T) {
	st := newTestState(t)
	st.Page = PageSettings
	tester := mygoui.NewTester(st.View, settingsWidth, settingsMinH)
	t.Cleanup(tester.Close)

	for _, tc := range []struct {
		tab   SettingsTab
		label string
	}{
		{SettingsWriting, st.T().FixRephrase},
		{SettingsModel, st.T().ChatGPTPlan},
		{SettingsModel, st.T().Reasoning},
		{SettingsGeneral, st.T().MenuBar},
	} {
		st.SelectSettingsTab(tc.tab)
		tester.Frame()
		if err := tester.Click(tc.label); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.Saver.Flush(); err != nil {
		t.Fatal(err)
	}
	got := settings.Load(st.SettingsPath)
	if got.FixRephrase || !got.ReasoningEnabled || got.MenuBar {
		t.Fatalf("saved switches: rephrase=%v, reasoning=%v, menu bar=%v", got.FixRephrase, got.ReasoningEnabled, got.MenuBar)
	}
}

func TestShortcutOnlySavesUserEdits(t *testing.T) {
	st := newTestState(t)
	st.Page = PageSettings
	st.SelectSettingsTab(SettingsGeneral)
	tester := mygoui.NewTester(st.View, settingsWidth, settingsMinH)
	t.Cleanup(tester.Close)
	tester.Frame()

	shortcut := st.ShortcutSig.Peek()
	st.ShortcutSig.Set(mygoui.KeyShortcut{})
	tester.Frame()
	if st.Settings.Shortcut == "" {
		t.Fatal("refreshing the recorder cleared the saved shortcut")
	}
	st.ShortcutSig.Set(shortcut)
	tester.Frame()

	if err := tester.Click(st.T().OpenFettle); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, mygoui.KeyBackspace)
	if err := st.Saver.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load(st.SettingsPath).Shortcut; got != "" {
		t.Fatalf("cleared shortcut saved as %q", got)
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

func TestCompleteIgnoresTypographicQuoteSwaps(t *testing.T) {
	st := Complete(prompts.Fix(), `I'm sure he said "hi".`, "I’m sure he said “hi”.", "empty")
	if st.Kind != StatusDone {
		t.Fatalf("expected StatusDone, got %v", st.Kind)
	}
	if st.Text != `I'm sure he said "hi".` {
		t.Fatalf("unexpected text: %q", st.Text)
	}
	if diff.Changed(st.Changes) || len(diff.Marks(st.Changes)) != 0 {
		t.Fatalf("expected no changes or underline marks, got changes=%v marks=%v", st.Changes, diff.Marks(st.Changes))
	}

	// Real typo next to straight apostrophe only marks the typo, not "I'm".
	st = Complete(prompts.Fix(), "I'm goign home.", "I’m going home.", "empty")
	if st.Text != "I'm going home." {
		t.Fatalf("unexpected text: %q", st.Text)
	}
	marks := diff.Marks(st.Changes)
	if len(marks) != 1 || marks[0] != (diff.Range{Start: 4, End: 9}) {
		t.Fatalf("expected only typo range [4,9], got %v", marks)
	}
}
