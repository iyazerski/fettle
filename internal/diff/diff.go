package diff

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// diffTimeout bounds expensive searches on long rewrites; falls back to a coarser diff.
const diffTimeout = time.Second

type Kind uint8

const (
	Same Kind = iota
	Removed
	Added
)

type Piece struct {
	Kind Kind
	Text string
}

type Range struct {
	Start int
	End   int
}

func (r Range) Len() int { return r.End - r.Start }

type CharEdit struct {
	Range Range
	Text  string
}

// Words diffs old and new at word boundaries and groups changes separated only
// by whitespace into a single phrase replacement.
func Words(oldText, newText string) []Piece {
	if oldText == newText {
		if oldText == "" {
			return nil
		}
		return []Piece{{Kind: Same, Text: oldText}}
	}
	oldToks := splitWordBounds(oldText)
	newToks := splitWordBounds(newText)
	ops := diffSlices(oldToks, newToks, diffTimeout)

	var out []Piece
	for i := 0; i < len(ops); {
		if ops[i].tag == tagEqual {
			var same strings.Builder
			for i < len(ops) && ops[i].tag == tagEqual {
				same.WriteString(ops[i].value)
				i++
			}
			push(&out, Same, same.String())
			continue
		}
		var removed, added strings.Builder
	bridge:
		for i < len(ops) {
			cur := ops[i]
			bridges := cur.tag == tagEqual &&
				strings.TrimSpace(cur.value) == "" &&
				i+1 < len(ops) && ops[i+1].tag != tagEqual
			switch {
			case cur.tag == tagDelete:
				removed.WriteString(cur.value)
			case cur.tag == tagInsert:
				added.WriteString(cur.value)
			case bridges:
				removed.WriteString(cur.value)
				added.WriteString(cur.value)
			default:
				break bridge
			}
			i++
		}
		push(&out, Removed, removed.String())
		push(&out, Added, added.String())
	}
	return out
}

func push(out *[]Piece, kind Kind, text string) {
	if text == "" {
		return
	}
	if n := len(*out); n > 0 && (*out)[n-1].Kind == kind {
		(*out)[n-1].Text += text
		return
	}
	*out = append(*out, Piece{Kind: kind, Text: text})
}

type NumberedPiece struct {
	Change int // -1 for Same, >=0 for numbered change groups
	Piece  Piece
}

// Numbered assigns contiguous removed/added groups sequential IDs from 0;
// unchanged pieces have Change == -1.
func Numbered(pieces []Piece) []NumberedPiece {
	out := make([]NumberedPiece, len(pieces))
	next := 0
	prev := Same
	for i, p := range pieces {
		change := -1
		if p.Kind != Same {
			if prev == Same {
				change = next
				next++
			} else {
				change = next - 1
			}
		}
		prev = p.Kind
		out[i] = NumberedPiece{Change: change, Piece: p}
	}
	return out
}

// Keep settles change group n to side (Removed or Added) and merges adjacent Same pieces.
func Keep(pieces []Piece, n int, side Kind) []Piece {
	out := make([]Piece, 0, len(pieces))
	for _, item := range Numbered(pieces) {
		p := item.Piece
		if item.Change == n {
			if p.Kind != side {
				continue
			}
			p.Kind = Same
		}
		push(&out, p.Kind, p.Text)
	}
	return out
}

// Result reconstructs the accepted text (excluding Removed pieces).
func Result(pieces []Piece) string {
	var b strings.Builder
	for _, p := range pieces {
		if p.Kind != Removed {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// Changed reports whether any piece is Removed or Added.
func Changed(pieces []Piece) bool {
	for _, p := range pieces {
		if p.Kind != Same {
			return true
		}
	}
	return false
}

// Edits returns rune-indexed edits in reverse order so applying one does not
// shift the remaining ranges.
func Edits(pieces []Piece) []CharEdit {
	var out []CharEdit
	at := 0
	prev := Same
	for _, p := range pieces {
		if p.Kind != Same && prev == Same {
			out = append(out, CharEdit{Range: Range{Start: at, End: at}})
		}
		switch p.Kind {
		case Same:
			at += utf8.RuneCountInString(p.Text)
		case Removed:
			at += utf8.RuneCountInString(p.Text)
			out[len(out)-1].Range.End = at
		case Added:
			out[len(out)-1].Text += p.Text
		}
		prev = p.Kind
	}
	slices.Reverse(out)
	return out
}

// Marks returns sorted, merged UTF-16 code unit ranges in the old text.
// Insertions mark the adjoining word: the preceding word for a comma after it,
// or the following word for an insertion before it.
func Marks(pieces []Piece) []Range {
	var old []uint16
	for _, p := range pieces {
		if p.Kind != Added {
			for _, r := range p.Text {
				old = utf16.AppendRune(old, r)
			}
		}
	}
	isWord := func(u uint16) bool {
		// Unpaired surrogate (part of a supplementary plane character) counts as word.
		if u >= 0xD800 && u <= 0xDFFF {
			return true
		}
		r := rune(u)
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	}

	var marks []Range
	at := 0
	afterRemoved := false
	for _, p := range pieces {
		uLen := utf16Len(p.Text)
		switch {
		case p.Kind == Same:
			at += uLen
		case p.Kind == Removed:
			leadTrimmed := strings.TrimLeftFunc(p.Text, unicode.IsSpace)
			if trimmed := strings.TrimRightFunc(leadTrimmed, unicode.IsSpace); trimmed != "" {
				start := at + utf16Len(p.Text[:len(p.Text)-len(leadTrimmed)])
				marks = append(marks, Range{Start: start, End: start + utf16Len(trimmed)})
			}
			at += uLen
		case p.Kind == Added && afterRemoved:
			// Replacement already marked by Removed.
		case p.Kind == Added:
			joined := at > 0 && isWord(old[at-1])
			var start, end int
			if joined {
				start = 0
				for i := at - 1; i >= 0; i-- {
					if !isWord(old[i]) {
						start = i + 1
						break
					}
				}
				end = at
			} else {
				start = at
				end = len(old)
				for i := at; i < len(old); i++ {
					if !isWord(old[i]) {
						end = i
						break
					}
				}
			}
			if start < end {
				marks = append(marks, Range{Start: start, End: end})
			}
		}
		afterRemoved = p.Kind == Removed
	}

	slices.SortFunc(marks, func(a, b Range) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	if len(marks) <= 1 {
		return marks
	}
	merged := marks[:1]
	for _, next := range marks[1:] {
		last := &merged[len(merged)-1]
		if next.Start <= last.End {
			if next.End > last.End {
				last.End = next.End
			}
		} else {
			merged = append(merged, next)
		}
	}
	return merged
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

type EqualAlign struct {
	Old      Range
	NewStart int
}

// AlignRunes returns equal rune spans between oldText and newText.
func AlignRunes(oldText, newText string, timeout time.Duration) []EqualAlign {
	if oldText == newText {
		if n := utf8.RuneCountInString(oldText); n > 0 {
			return []EqualAlign{{Old: Range{Start: 0, End: n}, NewStart: 0}}
		}
		return nil
	}
	oldRunes := []rune(oldText)
	newRunes := []rune(newText)
	ops := diffSlices(oldRunes, newRunes, timeout)
	var out []EqualAlign
	oldAt, newAt := 0, 0
	for _, op := range ops {
		switch op.tag {
		case tagEqual:
			if len(out) > 0 && out[len(out)-1].Old.End == oldAt && out[len(out)-1].NewStart+out[len(out)-1].Old.Len() == newAt {
				out[len(out)-1].Old.End++
			} else {
				out = append(out, EqualAlign{
					Old:      Range{Start: oldAt, End: oldAt + 1},
					NewStart: newAt,
				})
			}
			oldAt++
			newAt++
		case tagDelete:
			oldAt++
		case tagInsert:
			newAt++
		}
	}
	return out
}

// splitWordBounds splits s into tokens approximating UAX #29 word boundaries:
// - contiguous Latin/Cyrillic/etc. letters/digits (joining internal apostrophes like don't) stay together
// - CJK ideographs split per character (matching UAX #29)
// - whitespace runs stay together
// - each punctuation/symbol is its own token
func splitWordBounds(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	i := 0
	for i < len(s) {
		r, w := utf8.DecodeRuneInString(s[i:])
		switch {
		case isIdeograph(r):
			out = append(out, s[i:i+w])
			i += w
		case isWordRune(r):
			start := i
			i += w
			for i < len(s) {
				nr, nw := utf8.DecodeRuneInString(s[i:])
				if isWordRune(nr) && !isIdeograph(nr) {
					i += nw
					continue
				}
				// Mid-word apostrophe (e.g. don't, it's) followed by a word letter.
				if (nr == '\'' || nr == '\u2019') && i+nw < len(s) {
					after, _ := utf8.DecodeRuneInString(s[i+nw:])
					if isWordRune(after) && !isIdeograph(after) {
						i += nw
						continue
					}
				}
				break
			}
			out = append(out, s[start:i])
		case r == '\r' || r == '\n':
			if r == '\r' && i+w < len(s) && s[i+w] == '\n' {
				out = append(out, s[i:i+w+1])
				i += w + 1
			} else {
				out = append(out, s[i:i+w])
				i += w
			}
		case unicode.IsSpace(r):
			start := i
			i += w
			for i < len(s) {
				nr, nw := utf8.DecodeRuneInString(s[i:])
				if !unicode.IsSpace(nr) || nr == '\r' || nr == '\n' {
					break
				}
				i += nw
			}
			out = append(out, s[start:i])
		default:
			out = append(out, s[i:i+w])
			i += w
		}
	}
	return out
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_'
}

func isIdeograph(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

type diffTag uint8

const (
	tagEqual diffTag = iota
	tagDelete
	tagInsert
)

type diffOp[T comparable] struct {
	tag   diffTag
	value T
}

// diffSlices runs Myers O((N+M)*D) diff with common prefix/suffix stripping and a deadline fallback.
func diffSlices[T comparable](a, b []T, timeout time.Duration) []diffOp[T] {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	aRem := a[prefix:]
	bRem := b[prefix:]
	suffix := 0
	for suffix < len(aRem) && suffix < len(bRem) && aRem[len(aRem)-1-suffix] == bRem[len(bRem)-1-suffix] {
		suffix++
	}
	aMid := aRem[:len(aRem)-suffix]
	bMid := bRem[:len(bRem)-suffix]

	out := make([]diffOp[T], 0, len(a)+len(b))
	for _, v := range a[:prefix] {
		out = append(out, diffOp[T]{tag: tagEqual, value: v})
	}
	if len(aMid) > 0 || len(bMid) > 0 {
		mid := myers(aMid, bMid, time.Now().Add(timeout))
		out = append(out, mid...)
	}
	for _, v := range aRem[len(aRem)-suffix:] {
		out = append(out, diffOp[T]{tag: tagEqual, value: v})
	}
	shiftRight(out)
	return out
}

// shiftRight slides pure insert/delete runs right when the next equal token matches
// the run's first token, keeping leading spaces outside insertions ("to {+the +}store").
func shiftRight[T comparable](ops []diffOp[T]) {
	for i := 0; i < len(ops); {
		tag := ops[i].tag
		if tag == tagEqual {
			i++
			continue
		}
		j := i + 1
		for j < len(ops) && ops[j].tag == tag {
			j++
		}
		for j < len(ops) && ops[j].tag == tagEqual && ops[i].value == ops[j].value {
			ops[i].tag = tagEqual
			ops[j].tag = tag
			i++
			j++
		}
		i = j
	}
}

func myers[T comparable](a, b []T, deadline time.Time) []diffOp[T] {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]diffOp[T], m)
		for i, v := range b {
			out[i] = diffOp[T]{tag: tagInsert, value: v}
		}
		return out
	}
	if m == 0 {
		out := make([]diffOp[T], n)
		for i, v := range a {
			out[i] = diffOp[T]{tag: tagDelete, value: v}
		}
		return out
	}

	maxD := n + m
	offset := maxD
	v := make([]int, 2*maxD+1)
	var trace [][]int

	for d := 0; d <= maxD; d++ {
		if d&63 == 63 && time.Now().After(deadline) {
			// Fallback: replace all remaining tokens.
			out := make([]diffOp[T], 0, n+m)
			for _, x := range a {
				out = append(out, diffOp[T]{tag: tagDelete, value: x})
			}
			for _, y := range b {
				out = append(out, diffOp[T]{tag: tagInsert, value: y})
			}
			return out
		}
		snap := make([]int, 2*d+1)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			snap[k+d] = x
			if x >= n && y >= m {
				trace = append(trace, snap)
				return backtrack(a, b, trace)
			}
		}
		trace = append(trace, snap)
	}
	return nil
}

func backtrack[T comparable](a, b []T, trace [][]int) []diffOp[T] {
	x, y := len(a), len(b)
	var rev []diffOp[T]
	for d := range slices.Backward(trace) {
		k := x - y
		var prevK int
		if d == 0 {
			for x > 0 && y > 0 {
				x--
				y--
				rev = append(rev, diffOp[T]{tag: tagEqual, value: a[x]})
			}
			break
		}
		prev := trace[d-1]
		getPrev := func(kk int) int {
			return prev[kk+(d-1)]
		}
		if k == -d || (k != d && getPrev(k-1) < getPrev(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := getPrev(prevK)
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, diffOp[T]{tag: tagEqual, value: a[x]})
		}
		if x == prevX {
			y--
			rev = append(rev, diffOp[T]{tag: tagInsert, value: b[y]})
		} else {
			x--
			rev = append(rev, diffOp[T]{tag: tagDelete, value: a[x]})
		}
	}
	slices.Reverse(rev)
	return rev
}
