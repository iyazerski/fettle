// Package rich edits HTML, RTF, and Chromium/Slack custom clipboard payloads
// while preserving inline formatting and links.
package rich

import (
	"encoding/binary"
	"encoding/json"
	"html"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/iyazerski/fettle/internal/diff"
)

const (
	Plain     = "public.utf8-plain-text"
	HTML      = "public.html"
	RTF       = "public.rtf"
	WebCustom = "org.chromium.web-custom-data"
	Texty     = "slack/texty"
	WebPlain  = "text/plain"

	alignTimeout = 200 * time.Millisecond
)

var hiddenTags = []string{"head", "script", "style", "title"}

type Item struct {
	Kind string
	Data []byte
}

type Clip []Item

func PlainClip(text string) Clip {
	return Clip{{Kind: Plain, Data: []byte(text)}}
}

// RTFEditor edits text runs inside RTF bytes, returning modified RTF bytes or nil if unchanged/failed.
type RTFEditor func(rtf []byte, edit func(runs []string) bool) []byte

// Replacement applies the edits from oldText -> newText across supported rich formats.
// Formats that cannot accept the exact same edits are dropped.
func Replacement(clip Clip, oldText, newText string, editRTF RTFEditor) Clip {
	edits := diff.Edits(diff.Words(oldText, newText))
	editFn := func(texts []string) bool {
		return applyEdits(texts, oldText, edits)
	}
	out := PlainClip(newText)
	for _, item := range clip {
		var changed []byte
		switch item.Kind {
		case HTML:
			changed = editHTML(item.Data, editFn)
		case RTF:
			if editRTF != nil {
				changed = editRTF(item.Data, editFn)
			}
		case WebCustom:
			changed = editWebCustom(item.Data, newText, editFn)
		}
		if changed != nil {
			out = append(out, Item{Kind: item.Kind, Data: changed})
		}
	}
	return out
}

func applyEdits(texts []string, oldText string, edits []diff.CharEdit) bool {
	joined := strings.Join(texts, "")
	same := diff.AlignRunes(oldText, joined, alignTimeout)

	type movedEdit struct {
		r    diff.Range
		text string
	}
	moved := make([]movedEdit, 0, len(edits))
	for _, e := range edits {
		found := false
		for _, s := range same {
			if s.Old.Start <= e.Range.Start && e.Range.End <= s.Old.End {
				start := s.NewStart + e.Range.Start - s.Old.Start
				moved = append(moved, movedEdit{
					r:    diff.Range{Start: start, End: start + e.Range.Len()},
					text: e.Text,
				})
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, m := range moved {
		splice(texts, m.r, m.text)
	}
	return true
}

func splice(texts []string, r diff.Range, replacement string) {
	ownerChar := r.Start
	hasOwnerChar := true
	if r.Start == r.End {
		if r.Start == 0 {
			hasOwnerChar = false
		} else {
			ownerChar = r.Start - 1
		}
	}
	ownerIdx := -1
	ownerAt := 0
	start := 0
	for i := range texts {
		piece := texts[i]
		rLen := utf8.RuneCountInString(piece)
		end := start + rLen
		if ownerIdx == -1 && start < end && (!hasOwnerChar || (start <= ownerChar && ownerChar < end)) {
			ownerIdx = i
			ownerAt = r.Start - start
		}
		cutStart := max(r.Start, start)
		cutEnd := min(r.End, end)
		if cutStart < cutEnd {
			bStart := runeByteOffset(piece, cutStart-start)
			bEnd := runeByteOffset(piece, cutEnd-start)
			texts[i] = piece[:bStart] + piece[bEnd:]
		}
		start = end
	}
	if ownerIdx >= 0 {
		at := runeByteOffset(texts[ownerIdx], ownerAt)
		texts[ownerIdx] = texts[ownerIdx][:at] + replacement + texts[ownerIdx][at:]
	}
}

func runeByteOffset(s string, n int) int {
	if n <= 0 {
		return 0
	}
	count := 0
	for idx := range s {
		if count == n {
			return idx
		}
		count++
	}
	return len(s)
}

func editHTML(data []byte, edit func([]string) bool) []byte {
	if !utf8.Valid(data) {
		return nil
	}
	source := string(data)
	nodes := htmlTextNodes(source)
	texts := make([]string, len(nodes))
	orig := make([]string, len(nodes))
	for i, r := range nodes {
		decoded := html.UnescapeString(source[r.Start:r.End])
		texts[i] = decoded
		orig[i] = decoded
	}
	if !edit(texts) {
		return nil
	}
	var out strings.Builder
	out.Grow(len(source))
	at := 0
	for i, r := range nodes {
		out.WriteString(source[at:r.Start])
		if texts[i] == orig[i] {
			out.WriteString(source[r.Start:r.End])
		} else {
			out.WriteString(encodeHTMLText(texts[i]))
		}
		at = r.End
	}
	out.WriteString(source[at:])
	return []byte(out.String())
}

// encodeHTMLText escapes &, <, and > without mangling quotes inside text nodes.
func encodeHTMLText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func htmlTextNodes(src string) []diff.Range {
	var out []diff.Range
	hidden := ""
	at := 0
	for at < len(src) {
		rest := src[at:]
		if strings.HasPrefix(rest, "<!--") {
			if idx := strings.Index(rest, "-->"); idx >= 0 {
				at += idx + 3
			} else {
				at = len(src)
			}
			continue
		}
		if strings.HasPrefix(rest, "<") {
			tag := rest[1:]
			end := len(tag)
			if idx := strings.IndexByte(tag, '>'); idx >= 0 {
				end = idx + 1
			}
			closing := strings.HasPrefix(tag, "/")
			nameSrc := strings.TrimPrefix(tag, "/")
			nameEnd := 0
			for nameEnd < len(nameSrc) {
				c := nameSrc[nameEnd]
				if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
					break
				}
				nameEnd++
			}
			name := strings.ToLower(nameSrc[:nameEnd])
			if hidden != "" && closing && hidden == name {
				hidden = ""
			} else if hidden == "" && !closing && slices.Contains(hiddenTags, name) {
				hidden = name
			}
			at += 1 + end
			continue
		}
		end := len(rest)
		if idx := strings.IndexByte(rest, '<'); idx >= 0 {
			end = idx
		}
		if hidden == "" {
			out = append(out, diff.Range{Start: at, End: at + end})
		}
		at += end
	}
	return out
}

type pickleEntry struct {
	Kind  string
	Value string
}

func editWebCustom(data []byte, newText string, edit func([]string) bool) []byte {
	entries, ok := unpickle(data)
	if !ok {
		return nil
	}
	textyIdx := -1
	for i, e := range entries {
		if e.Kind == Texty {
			textyIdx = i
			break
		}
	}
	if textyIdx < 0 {
		return nil
	}
	edited, ok := editTexty(entries[textyIdx].Value, edit)
	if !ok {
		return nil
	}
	entries[textyIdx].Value = edited

	kept := entries[:0]
	for _, e := range entries {
		switch e.Kind {
		case Texty:
			kept = append(kept, e)
		case Plain, WebPlain:
			e.Value = newText
			kept = append(kept, e)
		}
	}
	return pickle(kept)
}

func editTexty(texty string, edit func([]string) bool) (string, bool) {
	var delta map[string]any
	if err := json.Unmarshal([]byte(texty), &delta); err != nil {
		return "", false
	}
	opsRaw, ok := delta["ops"].([]any)
	if !ok {
		return "", false
	}
	var texts []string
	for _, opAny := range opsRaw {
		op, ok := opAny.(map[string]any)
		if !ok {
			continue
		}
		if s, ok := op["insert"].(string); ok {
			texts = append(texts, s)
			op["insert"] = ""
		}
	}
	if !edit(texts) {
		return "", false
	}
	ti := 0
	filtered := opsRaw[:0]
	for _, opAny := range opsRaw {
		op, ok := opAny.(map[string]any)
		if !ok {
			filtered = append(filtered, opAny)
			continue
		}
		if _, ok := op["insert"].(string); ok {
			if ti >= len(texts) {
				return "", false
			}
			v := texts[ti]
			ti++
			if v == "" {
				continue
			}
			op["insert"] = v
		}
		filtered = append(filtered, op)
	}
	delta["ops"] = filtered
	out, err := json.Marshal(delta)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func unpickle(data []byte) ([]pickleEntry, bool) {
	if len(data) < 8 {
		return nil, false
	}
	at := 4
	take := func(n int) ([]byte, bool) {
		if n < 0 || at+n > len(data) {
			return nil, false
		}
		b := data[at : at+n]
		at += (n + 3) &^ 3
		return b, true
	}
	readU32 := func() (uint32, bool) {
		b, ok := take(4)
		if !ok {
			return 0, false
		}
		return binary.LittleEndian.Uint32(b), true
	}
	readStr := func() (string, bool) {
		n, ok := readU32()
		if !ok {
			return "", false
		}
		b, ok := take(int(n) * 2)
		if !ok {
			return "", false
		}
		units := make([]uint16, n)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		return string(utf16.Decode(units)), true
	}

	count, ok := readU32()
	if !ok {
		return nil, false
	}
	out := make([]pickleEntry, 0, count)
	for range count {
		k, ok := readStr()
		if !ok {
			return nil, false
		}
		v, ok := readStr()
		if !ok {
			return nil, false
		}
		out = append(out, pickleEntry{Kind: k, Value: v})
	}
	return out, true
}

func pickle(entries []pickleEntry) []byte {
	var body []byte
	body = binary.LittleEndian.AppendUint32(body, uint32(len(entries)))
	appendStr := func(s string) {
		units := utf16.Encode([]rune(s))
		body = binary.LittleEndian.AppendUint32(body, uint32(len(units)))
		for _, u := range units {
			body = binary.LittleEndian.AppendUint16(body, u)
		}
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	for _, e := range entries {
		appendStr(e.Kind)
		appendStr(e.Value)
	}
	out := make([]byte, 0, 4+len(body))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	out = append(out, body...)
	return out
}
