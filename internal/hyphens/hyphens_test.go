package hyphens

import "testing"

func TestRestore(t *testing.T) {
	cases := []struct {
		original string
		answer   string
		want     string
	}{
		{"xyz - zyz", "xyz—zyz", "xyz - zyz"},
		{"xyz - zyz", "xyz – zyz", "xyz - zyz"},
		{"a - b", "а — б", "а - б"},
		{"- one\n- two", "— one\n— two", "- one\n- two"},
		{"pages 10-20", "pages 10–20", "pages 10-20"},
		{"a — b", "a — b – c", "a — b - c"},
		{"plain text", "plain text", "plain text"},
	}
	for _, tc := range cases {
		if got := Restore(tc.original, tc.answer); got != tc.want {
			t.Errorf("Restore(%q, %q) = %q, want %q", tc.original, tc.answer, got, tc.want)
		}
	}
}
