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
	avail  llm.Availability
	reply  string
	deltas []string
}

func (f fakeOnDevice) Availability() llm.Availability { return f.avail }

func (f fakeOnDevice) Stream(_ context.Context, _, _ string, onDelta func(string)) error {
	if len(f.deltas) > 0 {
		for _, d := range f.deltas {
			onDelta(d)
		}
		return nil
	}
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
	tester := mygoui.NewTester(st.View, 560, 720)

	st.Page = PageSettings
	st.bump()
	tester.Frame()
	if _, ok := tester.Find("Settings"); !ok {
		t.Fatal("expected Settings header")
	}

	st.Page = PageOnboarding
	for _, step := range allSteps {
		st.Step = step
		st.bump()
		tester.Frame()
	}
}
