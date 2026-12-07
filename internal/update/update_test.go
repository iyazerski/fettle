package update

import "testing"

func TestIsNewer(t *testing.T) {
	cases := []struct {
		cand, cur string
		want      bool
	}{
		{"0.6.0", "0.5.0", true},
		{"0.5.1", "0.5.0", true},
		{"1.0.0", "0.9.9", true},
		{"0.5.0", "0.5.0", false},
		{"0.4.9", "0.5.0", false},
	}
	for _, tc := range cases {
		got, err := isNewer(tc.cand, tc.cur)
		if err != nil || got != tc.want {
			t.Errorf("isNewer(%q, %q) = (%v, %v), want %v", tc.cand, tc.cur, got, err, tc.want)
		}
	}
}
