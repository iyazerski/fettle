package prompts

import (
	"strings"
	"testing"
)

func TestSystemPrompts(t *testing.T) {
	tr := System(Translate(), "Polish")
	if !strings.Contains(tr, "into Polish.") || strings.Contains(tr, "<language>") {
		t.Fatalf("unexpected translate prompt: %q", tr)
	}
	rw := System(Rewrite(StyleShorter), "Polish")
	if !strings.Contains(rw, "so it is shorter:") || strings.Contains(rw, "<style>") {
		t.Fatalf("unexpected rewrite prompt: %q", rw)
	}
}
