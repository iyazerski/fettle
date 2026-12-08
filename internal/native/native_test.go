//go:build darwin

package native

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/iyazerski/fettle/internal/rich"
)

func TestInitAndPreferredLanguages(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	langs := PreferredLanguages()
	if len(langs) == 0 {
		t.Fatal("expected at least one preferred language")
	}
	t.Logf("preferred languages: %v, on-device availability: %d", langs, OnDevice{}.Availability())
}

func TestRTFReplacementKeepsStyles(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	// Minimal RTF with bold "bold wrod"
	rtf := []byte(`{\rtf1\ansi {\fonttbl\f0 Helvetica;}\f0\fs24 Ths is a {\b bold wrod} here.}`)
	oldText := "Ths is a bold wrod here."
	newText := "This is a bold word here."

	clip := rich.Clip{{Kind: rich.RTF, Data: rtf}}
	out := rich.Replacement(clip, oldText, newText, EditRTF)
	var gotRTF []byte
	for _, it := range out {
		if it.Kind == rich.RTF {
			gotRTF = it.Data
		}
	}
	if len(gotRTF) == 0 {
		t.Fatal("expected edited RTF output")
	}
	s := string(gotRTF)
	if !strings.Contains(s, "This is a ") || !strings.Contains(s, "bold word") || !strings.Contains(s, `\b`) {
		t.Fatalf("edited RTF lost text or bold style:\n%s", s)
	}
}

func TestAXWakerEndsWaitEarly(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	wakerCh := make(chan *AXWaker, 1)
	goCh := make(chan struct{})
	resCh := make(chan [2]time.Duration, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		w := NewAXWaker()
		wakerCh <- w
		if w == nil {
			resCh <- [2]time.Duration{}
			return
		}
		defer w.Close()
		<-goCh
		start := time.Now()
		AXWait(5 * time.Second)
		early := time.Since(start)
		start = time.Now()
		AXWait(5 * time.Second)
		late := time.Since(start)
		resCh <- [2]time.Duration{early, late}
	}()

	w := <-wakerCh
	if w == nil {
		t.Fatal("NewAXWaker returned nil")
	}
	w.Wake()
	close(goCh)
	time.Sleep(100 * time.Millisecond)
	w.Wake()
	res := <-resCh
	if res[0] >= time.Second || res[1] >= time.Second {
		t.Fatalf("waker did not interrupt waits promptly: early=%v late=%v", res[0], res[1])
	}
}

func TestExchangePathsSwapsFiles(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("alpha"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("beta"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ExchangePaths(a, b); err != nil {
		t.Fatalf("ExchangePaths: %v", err)
	}
	ga, _ := os.ReadFile(a)
	gb, _ := os.ReadFile(b)
	if string(ga) != "beta" || string(gb) != "alpha" {
		t.Fatalf("after swap: a=%q b=%q", ga, gb)
	}
}

func TestOverWordKeepsPanelAboveWordWhenGrowing(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	word := Rect{X: 300, Y: 700, W: 80, H: 20}
	const gap = 6.0

	_, ySmall, ok := OverWord(word, 560, 220, gap)
	if !ok {
		t.Skip("no display available")
	}
	_, yTall, ok := OverWord(word, 560, 420, gap)
	if !ok {
		t.Fatal("OverWord failed for taller panel")
	}
	if ySmall+220 > word.Y-gap {
		t.Fatalf("small panel bottom %.1f overlaps word top %.1f (gap %.1f)", ySmall+220, word.Y, gap)
	}
	if yTall+420 > word.Y-gap {
		t.Fatalf("tall panel bottom %.1f overlaps word top %.1f (gap %.1f)", yTall+420, word.Y, gap)
	}
	if yTall >= ySmall {
		t.Fatalf("expected taller panel to shift up: ySmall=%.1f yTall=%.1f", ySmall, yTall)
	}
}
