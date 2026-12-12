package document

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func units(s string) []uint16         { return utf16.Encode([]rune(s)) }
func show(u []uint16, r Range) string { return string(utf16.Decode(u[r.Start:r.End])) }

func checkAll(doc *Document) []string {
	var checked []string
	var id uint64 = 100
	for {
		req, ok := doc.Next(id)
		if !ok {
			break
		}
		text := string(utf16.Decode(req.Text))
		var found []Range
		at := 0
		for w := range strings.SplitSeq(text, " ") {
			wLen := len(units(w))
			if strings.HasPrefix(w, "x") {
				found = append(found, Range{Start: at, End: at + wLen})
			}
			at += wLen + 1
		}
		checked = append(checked, text)
		doc.Finish(id, found, true)
		id++
	}
	return checked
}

func marked(doc *Document) []string {
	var out []string
	for _, m := range doc.Mistakes() {
		out = append(out, show(doc.Text(), m))
	}
	return out
}

func TestChecksOnlyEditedParagraphs(t *testing.T) {
	cUnits := units("c")
	doc := New(units("a xold\nb xtwo\r\nc"), func(p []uint16) []Range {
		if slices.Equal(p, cUnits) {
			return []Range{{Start: 0, End: 1}}
		}
		return nil
	})
	if _, ok := doc.Next(1); ok {
		t.Fatal("initial document should have no unchecked paragraphs")
	}
	if !slices.Equal(marked(doc), []string{"c"}) {
		t.Fatalf("marked = %v", marked(doc))
	}

	doc.Edit(units("a xold\nb xtwo xmore\r\nc xnew\n\n42"))
	if got := checkAll(doc); !slices.Equal(got, []string{"b xtwo xmore", "c xnew"}) {
		t.Fatalf("checked = %v", got)
	}
	if got := marked(doc); !slices.Equal(got, []string{"xtwo", "xmore", "xnew"}) {
		t.Fatalf("marked = %v", got)
	}

	if start, ok := doc.Edit(units("a xold!\nb xtwo xmore\r\nc xnew\n\n42")); !ok || start != 0 {
		t.Fatalf("edit 1 = (%d, %v)", start, ok)
	}
	if got := marked(doc); !slices.Equal(got, []string{"xtwo", "xmore", "xnew"}) {
		t.Fatalf("marked = %v", got)
	}
	if start, ok := doc.Edit(units("a xold!\nb xtwo xmXore\r\nc xnew\n\n42")); !ok || start != 8 {
		t.Fatalf("edit 2 = (%d, %v)", start, ok)
	}
	if got := marked(doc); !slices.Equal(got, []string{"xtwo", "xnew"}) {
		t.Fatalf("marked = %v", got)
	}
	if got := checkAll(doc); !slices.Equal(got, []string{"a xold!", "b xtwo xmXore"}) {
		t.Fatalf("checked = %v", got)
	}
	if got := marked(doc); !slices.Equal(got, []string{"xold!", "xtwo", "xmXore", "xnew"}) {
		t.Fatalf("marked = %v", got)
	}
	if _, ok := doc.Edit(units("a xold!\nb xtwo xmXore\r\nc xnew\n\n42")); ok {
		t.Fatal("no-op edit should return false")
	}
}

func TestInsertBeforeMistake(t *testing.T) {
	doc := New(units("xword"), func([]uint16) []Range { return []Range{{End: 5}} })
	doc.Edit(units("🙂 xword"))
	if got := marked(doc); !slices.Equal(got, []string{"xword"}) {
		t.Fatalf("marked = %v", got)
	}
}

func TestStaleCheckRechecks(t *testing.T) {
	doc := New(units("xa\nxb"), func([]uint16) []Range { return nil })
	doc.Edit(units("xa\nxbc"))
	req, ok := doc.Next(1)
	if !ok || string(utf16.Decode(req.Text)) != "xbc" {
		t.Fatalf("req = %+v, %v", req, ok)
	}
	doc.Edit(units("xa\nxbcd"))
	if _, ok := doc.Next(2); ok {
		t.Fatal("should allow only one check at a time")
	}
	if doc.Finish(1, nil, true) {
		t.Fatal("stale finish should return false")
	}
	if got := checkAll(doc); !slices.Equal(got, []string{"xbcd"}) {
		t.Fatalf("checked = %v", got)
	}
	if got := marked(doc); !slices.Equal(got, []string{"xbcd"}) {
		t.Fatalf("marked = %v", got)
	}
	doc.Edit(units("xa\nxbcde"))
	req3, _ := doc.Next(3)
	if doc.Finish(req3.ID, nil, false) {
		t.Fatal("failed finish should return false")
	}
	if got := marked(doc); !slices.Equal(got, []string{"xbcd"}) {
		t.Fatalf("marked = %v", got)
	}
	doc.Edit(units("xa\nxbcdef"))
	req4, _ := doc.Next(4)
	doc.Skip()
	if _, ok := doc.Next(5); ok {
		t.Fatal("skipped doc should have no next")
	}
	if doc.Finish(req4.ID, nil, true) {
		t.Fatal("finish after skip should return false")
	}
}
