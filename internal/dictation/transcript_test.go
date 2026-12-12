package dictation

import "testing"

func TestTranscriptKeepsEachPauseOnce(t *testing.T) {
	var tr Transcript
	steps := []struct {
		current string
		pause   bool
		want    string
	}{
		{"Nice", false, "Nice"},
		{"Nice it works", true, "Nice it works"},
		{"Really", false, "Nice it works Really"},
		{"Really well", true, "Nice it works Really well"},
		{"Really well.", false, "Nice it works Really well"},
		{"Nice it works really well today", true, "Nice it works really well today"},
		{"Thanks", false, "Nice it works really well today Thanks"},
	}
	for _, s := range steps {
		if got := tr.Take(s.current, s.pause); got != s.want {
			t.Fatalf("Take(%q, %v) = %q, want %q", s.current, s.pause, got, s.want)
		}
	}

	var tr2 Transcript
	tr2.Take("Nice it works", true)
	if got := tr2.Take("Nice, it works really well.", false); got != "Nice, it works really well." {
		t.Fatalf("full repeat got %q", got)
	}
}
