package prompts

import (
	"strings"
	"testing"
)

func TestSystemPrompts(t *testing.T) {
	tr := System(Translate(), Options{Language: "Polish"})
	if !strings.Contains(tr, "into Polish.") || strings.Contains(tr, "<language>") {
		t.Fatalf("unexpected translate prompt: %q", tr)
	}
	rw := System(Rewrite(StyleShorter), Options{Language: "Polish"})
	if !strings.Contains(rw, "so it is shorter:") || strings.Contains(rw, "<style>") {
		t.Fatalf("unexpected rewrite prompt: %q", rw)
	}

	nat := System(Fix(), Options{Rephrase: true})
	if !strings.Contains(nat, "sound natural to a native speaker") {
		t.Fatalf("expected natural fix prompt, got: %q", nat)
	}
	strict := System(Fix(), Options{
		Rephrase:     false,
		Vocabulary:   []string{"Fettle", "mygo"},
		Instructions: "Use British spelling",
	})
	if !strings.Contains(strict, "Do NOT rephrase") {
		t.Fatalf("expected strict fix prompt, got: %q", strict)
	}
	if !strings.Contains(strict, "Fettle, mygo") {
		t.Fatalf("expected custom vocabulary in prompt, got: %q", strict)
	}
	if !strings.Contains(strict, "Use British spelling") {
		t.Fatalf("expected extra instructions in prompt, got: %q", strict)
	}

	if d := Dictation([]string{"Fettle"}); !strings.Contains(d, "Fettle") {
		t.Fatalf("expected custom vocabulary in dictation prompt, got: %q", d)
	}
}
