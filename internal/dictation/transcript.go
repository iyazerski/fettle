package dictation

import (
	"strings"
	"unicode"
)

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
