// Package document tracks edited paragraphs in UTF-16 code units, matching macOS Accessibility.
package document

import (
	"slices"
	"unicode"
	"unicode/utf16"

	"github.com/iyazerski/fettle/internal/diff"
)

type Range = diff.Range

type Request struct {
	ID   uint64
	Text []uint16
}

type checkState struct {
	running  bool
	id       uint64
	span     Range
	outdated bool
}

type Document struct {
	text      []uint16
	mistakes  []Range
	unchecked []Range
	check     checkState
}

// New treats initial text as checked, restoring only mistakes returned by known.
func New(text []uint16, known func(paragraph []uint16) []Range) *Document {
	var mistakes []Range
	for start := 0; start < len(text); {
		span := Paragraph(text, start)
		if found := known(text[span.Start:span.End]); len(found) > 0 {
			for _, m := range found {
				mistakes = append(mistakes, Range{Start: m.Start + start, End: m.End + start})
			}
		}
		start = span.End + 1
	}
	return &Document{
		text:     slices.Clone(text),
		mistakes: mistakes,
	}
}

func (d *Document) Text() []uint16    { return d.text }
func (d *Document) Mistakes() []Range { return d.mistakes }

func (d *Document) Checking() (uint64, bool) {
	return d.check.id, d.check.running
}

// Edit updates the document and returns the start of the first affected paragraph.
func (d *Document) Edit(newText []uint16) (int, bool) {
	if slices.Equal(d.text, newText) {
		return 0, false
	}
	old := d.text
	prefix := 0
	for prefix < len(old) && prefix < len(newText) && old[prefix] == newText[prefix] {
		prefix++
	}
	room := min(len(old), len(newText)) - prefix
	suffix := 0
	for suffix < room && old[len(old)-1-suffix] == newText[len(newText)-1-suffix] {
		suffix++
	}
	ed := edit{
		start:  prefix,
		oldEnd: len(old) - suffix,
		newEnd: len(newText) - suffix,
	}

	kept := d.mistakes[:0]
	for _, m := range d.mistakes {
		if !ed.overlaps(m) {
			kept = append(kept, ed.mapRange(m))
		}
	}
	d.mistakes = kept

	for i, sp := range d.unchecked {
		d.unchecked[i] = ed.mapRange(sp)
	}
	if d.check.running {
		if ed.touches(d.check.span) {
			d.check.outdated = true
		}
		d.check.span = ed.mapRange(d.check.span)
		if d.check.outdated {
			d.unchecked = mark(d.unchecked, d.check.span)
		}
	}
	span := Range{
		Start: Paragraph(newText, ed.start).Start,
		End:   Paragraph(newText, ed.newEnd).End,
	}
	d.unchecked = mark(d.unchecked, span)
	d.text = append(d.text[:0], newText...)
	return span.Start, true
}

func (d *Document) Next(id uint64) (Request, bool) {
	if d.check.running {
		return Request{}, false
	}
	for len(d.unchecked) > 0 {
		first := d.unchecked[0]
		span := Paragraph(d.text, first.Start)
		restStart := min(span.End+1, first.End)
		if restStart >= first.End {
			d.unchecked = d.unchecked[1:]
		} else {
			d.unchecked[0] = Range{Start: restStart, End: first.End}
		}
		seg := d.text[span.Start:span.End]
		if hasLetter(seg) {
			d.check = checkState{running: true, id: id, span: span}
			return Request{ID: id, Text: slices.Clone(seg)}, true
		}
	}
	return Request{}, false
}

// Finish records mistakes for the running check; found == nil signals failure (keeps old marks).
func (d *Document) Finish(id uint64, found []Range, ok bool) bool {
	if !d.check.running || d.check.id != id {
		return false
	}
	span := d.check.span
	outdated := d.check.outdated
	d.check = checkState{}
	if !ok || outdated {
		return false
	}
	from := partitionPoint(d.mistakes, func(m Range) bool { return m.Start < span.Start })
	to := partitionPoint(d.mistakes, func(m Range) bool { return m.Start < span.End })
	shifted := make([]Range, len(found))
	for i, m := range found {
		shifted[i] = Range{Start: m.Start + span.Start, End: m.End + span.Start}
	}
	d.mistakes = slices.Replace(d.mistakes, from, to, shifted...)
	return true
}

func (d *Document) Skip() {
	d.unchecked = nil
	d.check = checkState{}
}

func mark(unchecked []Range, span Range) []Range {
	from := partitionPoint(unchecked, func(s Range) bool { return s.End < span.Start })
	to := partitionPoint(unchecked, func(s Range) bool { return s.Start <= span.End })
	if from < to {
		span.Start = min(span.Start, unchecked[from].Start)
		span.End = max(span.End, unchecked[to-1].End)
	}
	return slices.Replace(unchecked, from, to, span)
}

func partitionPoint(s []Range, pred func(Range) bool) int {
	lo, hi := 0, len(s)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if pred(s[mid]) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

type edit struct {
	start, oldEnd, newEnd int
}

func (e edit) overlaps(r Range) bool { return r.Start < e.oldEnd && r.End > e.start }
func (e edit) touches(r Range) bool  { return r.Start <= e.oldEnd && r.End >= e.start }
func (e edit) mapRange(r Range) Range {
	return Range{
		Start: e.position(r.Start, e.start),
		End:   e.position(r.End, e.newEnd),
	}
}
func (e edit) position(at, inside int) int {
	if at <= e.start {
		return at
	}
	if at >= e.oldEnd {
		return at - e.oldEnd + e.newEnd
	}
	return inside
}

func isBreak(u uint16) bool {
	return u == 0x0A || u == 0x0D || u == 0x2028 || u == 0x2029
}

func Paragraph(text []uint16, at int) Range {
	if at > len(text) {
		at = len(text)
	}
	start := 0
	for i := at - 1; i >= 0; i-- {
		if isBreak(text[i]) {
			start = i + 1
			break
		}
	}
	end := len(text)
	for i := at; i < len(text); i++ {
		if isBreak(text[i]) {
			end = i
			break
		}
	}
	return Range{Start: start, End: end}
}

func hasLetter(units []uint16) bool {
	for _, r := range utf16.Decode(units) {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
