package diff

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func show(pieces []Piece) string {
	var b strings.Builder
	for _, p := range pieces {
		switch p.Kind {
		case Same:
			b.WriteString(p.Text)
		case Removed:
			b.WriteString("[-" + p.Text + "-]")
		case Added:
			b.WriteString("{+" + p.Text + "+}")
		}
	}
	return b.String()
}

func side(pieces []Piece, skip Kind) string {
	var b strings.Builder
	for _, p := range pieces {
		if p.Kind != skip {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func TestWordsGroupsPhrasesAndMarks(t *testing.T) {
	cases := []struct {
		old, new, want string
		marked         []string
	}{
		{
			"I has went to store yesterday.",
			"I went to the store yesterday.",
			"I [-has -]went to {+the +}store yesterday.",
			[]string{"has", "store"},
		},
		{
			"We discussed about it on the meeting.",
			"We discussed it at the meeting.",
			"We discussed [-about -]it [-on-]{+at+} the meeting.",
			[]string{"about", "on"},
		},
		{
			"They was very tasty and I don't",
			"They were very tasty, and I don't",
			"They [-was-]{+were+} very tasty{+,+} and I don't",
			[]string{"was", "tasty"},
		},
		{
			"a b c d",
			"x y z d",
			"[-a b c-]{+x y z+} d",
			[]string{"a b c"},
		},
		{
			"Fine as is.\n",
			"Fine as is.\n",
			"Fine as is.\n",
			nil,
		},
		{
			"Это хорошо",
			"Это хорошо.",
			"Это хорошо{+.+}",
			[]string{"хорошо"},
		},
		{
			"我喜欢苹果",
			"我喜欢香蕉",
			"我喜欢[-苹果-]{+香蕉+}",
			[]string{"苹果"},
		},
	}

	for _, tc := range cases {
		pieces := Words(tc.old, tc.new)
		if got := show(pieces); got != tc.want {
			t.Errorf("%q -> %q: show = %q, want %q", tc.old, tc.new, got, tc.want)
		}
		if got := side(pieces, Added); got != tc.old {
			t.Errorf("%q -> %q: old side = %q", tc.old, tc.new, got)
		}
		if got := side(pieces, Removed); got != tc.new {
			t.Errorf("%q -> %q: new side = %q", tc.old, tc.new, got)
		}
		if got := Changed(pieces); got != (tc.old != tc.new) {
			t.Errorf("%q -> %q: Changed = %v", tc.old, tc.new, got)
		}
		edited := []rune(tc.old)
		for _, e := range Edits(pieces) {
			edited = slices.Replace(edited, e.Range.Start, e.Range.End, []rune(e.Text)...)
		}
		if string(edited) != tc.new {
			t.Errorf("%q -> %q: Edits produced %q", tc.old, tc.new, string(edited))
		}
		units := utf16.Encode([]rune(tc.old))
		var gotMarks []string
		for _, r := range Marks(pieces) {
			gotMarks = append(gotMarks, string(utf16.Decode(units[r.Start:r.End])))
		}
		if !slices.Equal(gotMarks, tc.marked) {
			t.Errorf("%q -> %q: Marks = %v, want %v", tc.old, tc.new, gotMarks, tc.marked)
		}
	}
}

func TestKeepSettlesOnlyTargetChange(t *testing.T) {
	oldText := "We discussed about it on the meeting."
	newText := "We discussed it at the meeting."
	pieces := Words(oldText, newText)

	cases := []struct {
		n    int
		side Kind
		want string
	}{
		{0, Removed, "We discussed about it [-on-]{+at+} the meeting."},
		{1, Removed, "We discussed [-about -]it on the meeting."},
		{1, Added, "We discussed [-about -]it at the meeting."},
	}
	for _, tc := range cases {
		got := Keep(pieces, tc.n, tc.side)
		if show(got) != tc.want {
			t.Errorf("Keep(%d, %v) = %q, want %q", tc.n, tc.side, show(got), tc.want)
		}
	}

	olds := Keep(Keep(pieces, 0, Removed), 0, Removed)
	if Result(olds) != oldText || Changed(olds) {
		t.Fatalf("keeping all Removed failed: %q changed=%v", Result(olds), Changed(olds))
	}
	news := Keep(Keep(pieces, 0, Added), 0, Added)
	if Result(news) != newText || Changed(news) {
		t.Fatalf("keeping all Added failed: %q changed=%v", Result(news), Changed(news))
	}
}
