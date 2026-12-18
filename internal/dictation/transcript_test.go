package dictation

import "testing"

func TestJoin(t *testing.T) {
	if got := Join("First.  ", " Second."); got != "First. Second." {
		t.Fatalf("joined transcript: %q", got)
	}
}
