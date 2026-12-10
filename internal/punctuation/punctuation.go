// Package punctuation restores the author's punctuation style where models
// substitute typographic dashes, quotes, apostrophes, ellipses, or spaces.
package punctuation

import (
	"strings"
	"time"
	"unicode"

	"github.com/iyazerski/fettle/internal/diff"
)

const alignTimeout = 200 * time.Millisecond

const (
	curlySingle = "‘’‚"
	curlyDouble = "“”„"
)

// Restore reverts typographic substitutions in text that original does not use
// (dashes, curly quotes/apostrophes, ellipses, non-breaking hyphens/spaces) and
// preserves the author's straight/curly quote style on unchanged positions.
func Restore(original, text string) string {
	text = restoreASCII(original, text)
	text = alignQuotes(original, text)
	return text
}

func restoreASCII(original, text string) string {
	missingEm := !strings.ContainsRune(original, '—')
	missingEn := !strings.ContainsRune(original, '–')
	missingNBHyphen := !strings.ContainsRune(original, '\u2011')
	missingSingle := !strings.ContainsAny(original, curlySingle)
	missingDouble := !strings.ContainsAny(original, curlyDouble)
	missingEllipsis := !strings.ContainsRune(original, '…')
	missingNBSP := !strings.ContainsRune(original, '\u00a0')
	missingNNBSP := !strings.ContainsRune(original, '\u202f')

	isDash := func(r rune) bool {
		return (missingEm && r == '—') || (missingEn && r == '–')
	}
	needsChange := func(r rune) bool {
		switch {
		case isDash(r):
			return true
		case missingNBHyphen && r == '\u2011':
			return true
		case missingSingle && isCurlySingle(r):
			return true
		case missingDouble && isCurlyDouble(r):
			return true
		case missingEllipsis && r == '…':
			return true
		case missingNBSP && r == '\u00a0':
			return true
		case missingNNBSP && r == '\u202f':
			return true
		default:
			return false
		}
	}
	if !strings.ContainsFunc(text, needsChange) {
		return text
	}

	isBlank := func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\u00a0' || r == '\u202f'
	}

	runes := []rune(text)
	out := make([]rune, 0, len(runes))

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case isDash(r):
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
		case missingNBHyphen && r == '\u2011':
			out = append(out, '-')
		case missingSingle && isCurlySingle(r):
			out = append(out, '\'')
		case missingDouble && isCurlyDouble(r):
			out = append(out, '"')
		case missingEllipsis && r == '…':
			out = append(out, '.', '.', '.')
		case (missingNBSP && r == '\u00a0') || (missingNNBSP && r == '\u202f'):
			out = append(out, ' ')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

func alignQuotes(original, text string) string {
	origCurlySingle := strings.ContainsAny(original, curlySingle)
	origStraightSingle := strings.ContainsRune(original, '\'')
	origCurlyDouble := strings.ContainsAny(original, curlyDouble)
	origStraightDouble := strings.ContainsRune(original, '"')

	needSingle := (origCurlySingle && strings.ContainsRune(text, '\'')) ||
		(origStraightSingle && strings.ContainsAny(text, curlySingle))
	needDouble := (origCurlyDouble && strings.ContainsRune(text, '"')) ||
		(origStraightDouble && strings.ContainsAny(text, curlyDouble))
	if !needSingle && !needDouble {
		return text
	}

	mixedSingle := origCurlySingle && origStraightSingle
	mixedDouble := origCurlyDouble && origStraightDouble
	evenStraightDouble := strings.Count(original, "\"")%2 == 0

	oldRunes := []rune(original)
	newRunes := []rune(text)
	aligned := diff.AlignRunes(foldQuotes(original), foldQuotes(text), alignTimeout)

	changed := false
	for _, span := range aligned {
		spanLen := span.Old.Len()
		for k := range spanLen {
			oldIdx := span.Old.Start + k
			oldR := oldRunes[oldIdx]
			newIdx := span.NewStart + k
			newR := newRunes[newIdx]
			if oldR == newR {
				continue
			}
			// Only revert straight <-> curly swaps, not directional fixes (e.g. ” -> “).
			if isStraightQuote(oldR) == isStraightQuote(newR) {
				continue
			}
			if isSingleQuote(oldR) {
				if !needSingle || (mixedSingle && spanLen < 2) {
					continue
				}
				// In mixed-quote text, only keep straight ' for mid-word apostrophes;
				// let the model close mismatched curly quotes like ‘hi' -> ‘hi’.
				if oldR == '\'' && !isMidWord(oldRunes, oldIdx) {
					continue
				}
			} else if isDoubleQuote(oldR) {
				if !needDouble || (mixedDouble && spanLen < 2) {
					continue
				}
				// Let the model close mismatched curly quotes like “hi" -> “hi”.
				if oldR == '"' && !evenStraightDouble {
					continue
				}
			} else {
				continue
			}
			newRunes[newIdx] = oldR
			changed = true
		}
	}

	// If original uses curly apostrophe ’ exclusively (e.g. macOS Smart Quotes),
	// match it for newly inserted mid-word apostrophes like dont -> don’t.
	if strings.ContainsRune(original, '’') && !origStraightSingle {
		for i := 1; i+1 < len(newRunes); i++ {
			if newRunes[i] == '\'' && isMidWord(newRunes, i) {
				newRunes[i] = '’'
				changed = true
			}
		}
	}

	if !changed {
		return text
	}
	return string(newRunes)
}

func foldQuotes(s string) string {
	return strings.Map(func(r rune) rune {
		if isCurlySingle(r) {
			return '\''
		}
		if isCurlyDouble(r) {
			return '"'
		}
		return r
	}, s)
}

func isCurlySingle(r rune) bool {
	return r == '‘' || r == '’' || r == '‚'
}

func isCurlyDouble(r rune) bool {
	return r == '“' || r == '”' || r == '„'
}

func isSingleQuote(r rune) bool {
	return r == '\'' || isCurlySingle(r)
}

func isDoubleQuote(r rune) bool {
	return r == '"' || isCurlyDouble(r)
}

func isStraightQuote(r rune) bool {
	return r == '\'' || r == '"'
}

func isMidWord(runes []rune, i int) bool {
	return i > 0 && i+1 < len(runes) && unicode.IsLetter(runes[i-1]) && unicode.IsLetter(runes[i+1])
}
