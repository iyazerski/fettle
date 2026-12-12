package dictation

import (
	"slices"
	"strings"
	"unicode"
)

// Transcript stitches SFSpeechRecognizer partial/final callbacks across pauses,
// deduplicating repeated segments when recognition restarts or stops.
type Transcript struct {
	said    string
	kept    string
	hasKept bool
}

func (t *Transcript) Take(current string, pause bool) string {
	if t.hasKept && sameWords(t.kept, current) {
		return t.said
	}
	words := current
	if t.said == "" || !startsWithWords(current, t.said) {
		words = Join(t.said, current)
	}
	if pause {
		t.kept = current
		t.hasKept = true
		t.said = words
	} else {
		t.kept = ""
		t.hasKept = false
	}
	return words
}

func Join(before, after string) string {
	b := strings.TrimRightFunc(before, unicode.IsSpace)
	a := strings.TrimLeftFunc(after, unicode.IsSpace)
	switch {
	case b == "":
		return a
	case a == "":
		return b
	default:
		return b + " " + a
	}
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

func startsWithWords(s, prefix string) bool {
	sw, pw := splitWords(s), splitWords(prefix)
	return len(sw) >= len(pw) && slices.EqualFunc(sw[:len(pw)], pw, strings.EqualFold)
}

func sameWords(a, b string) bool {
	return slices.EqualFunc(splitWords(a), splitWords(b), strings.EqualFold)
}
