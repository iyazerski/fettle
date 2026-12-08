// Package hyphens restores hyphens where models substitute em- or en-dashes.
package hyphens

import "strings"

// Restore replaces em/en-dashes in text that original lacks with spaced hyphens,
// or bare hyphens between ASCII digits (as in ranges like 10-20).
func Restore(original, text string) string {
	missingEm := !strings.ContainsRune(original, '—')
	missingEn := !strings.ContainsRune(original, '–')
	if !missingEm && !missingEn {
		return text
	}
	isDash := func(r rune) bool {
		return (missingEm && r == '—') || (missingEn && r == '–')
	}
	if !strings.ContainsFunc(text, isDash) {
		return text
	}
	isBlank := func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\u00a0'
	}

	runes := []rune(text)
	out := make([]rune, 0, len(runes))

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if !isDash(r) {
			out = append(out, r)
			continue
		}
		prevDigit := len(out) > 0 && out[len(out)-1] >= '0' && out[len(out)-1] <= '9'
		nextDigit := i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9'
		if prevDigit && nextDigit {
			out = append(out, '-')
			continue
		}
		for len(out) > 0 && isBlank(out[len(out)-1]) {
			out = out[:len(out)-1]
		}
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, ' ')
		}
		out = append(out, '-')
		for i+1 < len(runes) && isBlank(runes[i+1]) {
			i++
		}
		if i+1 < len(runes) && runes[i+1] != '\n' {
			out = append(out, ' ')
		}
	}
	return string(out)
}
