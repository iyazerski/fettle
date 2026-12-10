package punctuation

import "testing"

func TestRestore(t *testing.T) {
	cases := []struct {
		name     string
		original string
		answer   string
		want     string
	}{
		// Dashes (existing hyphens behavior)
		{"em dash to hyphen", "xyz - zyz", "xyz—zyz", "xyz - zyz"},
		{"en dash to hyphen", "xyz - zyz", "xyz – zyz", "xyz - zyz"},
		{"cyrillic em dash", "a - b", "а — б", "а - б"},
		{"list em dash", "- one\n- two", "— one\n— two", "- one\n- two"},
		{"digit range en dash", "pages 10-20", "pages 10–20", "pages 10-20"},
		{"keep existing em dash", "a — b", "a — b – c", "a — b - c"},
		{"non-breaking hyphen", "well-known fact", "well\u2011known fact", "well-known fact"},
		{"keep existing non-breaking hyphen", "well\u2011known", "well\u2011known", "well\u2011known"},

		// Single quotes and apostrophes
		{"curly apostrophe to straight", "I'm happy", "I’m happy", "I'm happy"},
		{"missing apostrophe added as straight", "Im happy", "I’m happy", "I'm happy"},
		{"curly single quotes to straight", "He said 'hi'", "He said ‘hi’", "He said 'hi'"},
		{"german low single quote to straight", "Er sagte 'hi'", "Er sagte ‚hi‘", "Er sagte 'hi'"},
		{"keep curly apostrophe when original uses it", "I’m happy", "I’m happy", "I’m happy"},
		{"restore curly apostrophe from straight model output", "I’m going to work.", "I'm going to work.", "I’m going to work."},
		{"restore curly apostrophe and match inserted mid-word", "I’m sure you dont know.", "I'm sure you don't know.", "I’m sure you don’t know."},
		{"preserve mixed straight and curly apostrophes", "It’s fine, I'm sure.", "It’s fine, I’m sure.", "It’s fine, I'm sure."},
		{"keep closing curly quote when original has opening curly", "‘hi'", "‘hi’", "‘hi’"},

		// Double quotes
		{"curly double quotes to straight", `He said "hello"`, "He said “hello”", `He said "hello"`},
		{"german double quotes to straight", `Er sagte "Hallo"`, "Er sagte „Hallo“", `Er sagte "Hallo"`},
		{"keep curly double quotes when original uses them", "He said “hello”", "He said “hello”", "He said “hello”"},
		{"restore curly double quotes from straight model output", "He said “hello”", `He said "hello"`, "He said “hello”"},
		{"keep directional curly double quote fix", "He said ”hello“", "He said “hello”", "He said “hello”"},
		{"keep mismatched quote fix", `He said "hello’`, `He said "hello"`, `He said "hello"`},
		{"keep closing curly double quote when original has opening curly", `“hi"`, "“hi”", "“hi”"},
		{"preserve mixed straight and curly double quotes", `He said “a” and "b".`, "He said “a” and “b”.", `He said “a” and "b".`},
		{"mixed double quotes rewrite does not mismatch", "“foo” and \"bar\"", `"baz"`, `"baz"`},

		// Ellipsis and non-breaking spaces
		{"ellipsis to dots", "Wait...", "Wait…", "Wait..."},
		{"keep existing ellipsis", "Wait…", "Wait…", "Wait…"},
		{"narrow nbsp to space", "Meet at 3 PM", "Meet at 3\u202fPM", "Meet at 3 PM"},
		{"nbsp to space", "100 km", "100\u00a0km", "100 km"},
		{"keep existing nbsp", "100\u00a0km", "100\u00a0km", "100\u00a0km"},
		{"nbsp around replaced dash", "a - b", "a\u202f—\u202fb", "a - b"},

		// Plain text fast path
		{"plain text", "plain text", "plain text", "plain text"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Restore(tc.original, tc.answer); got != tc.want {
				t.Errorf("Restore(%q, %q) = %q, want %q", tc.original, tc.answer, got, tc.want)
			}
		})
	}
}
