package dictation

import (
	"strings"
	"unicode"
)

// Transcript stitches SFSpeechRecognizer partial/final callbacks across pauses,
// deduplicating repeated segments when recognition restarts or stops.
type Transcript struct {
	said string
	kept *string
}

func (t *Transcript) Take(current string, pause bool) string {
	if t.kept != nil && sameWords(*t.kept, current) {
		return t.said
	}
	if t.said != "" && startsWithWords(current, t.said) {
		return current
	}
	words := Join(t.said, current)
	if pause {
		c := current
		t.kept = &c
		t.said = words
	} else {
		t.kept = nil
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
	var out []string
	start := -1
	for i, r := range s {
		isWord := unicode.IsLetter(r) || unicode.IsNumber(r)
		if isWord {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			out = append(out, s[start:i])
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func startsWithWords(s, prefix string) bool {
	sw := splitWords(s)
	pw := splitWords(prefix)
	if len(sw) < len(pw) {
		return false
	}
	for i := range pw {
		if !strings.EqualFold(sw[i], pw[i]) {
			return false
		}
	}
	return true
}

func sameWords(a, b string) bool {
	aw := splitWords(a)
	bw := splitWords(b)
	if len(aw) != len(bw) {
		return false
	}
	for i := range aw {
		if !strings.EqualFold(aw[i], bw[i]) {
			return false
		}
	}
	return true
}
