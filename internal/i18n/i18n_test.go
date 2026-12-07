package i18n

import "testing"

func TestFromPreferred(t *testing.T) {
	cases := []struct {
		preferred []string
		want      Locale
	}{
		{[]string{"pt-BR", "en-US"}, Portuguese},
		{[]string{"uk-UA", "ru-RU", "en"}, Russian},
		{[]string{"zh-Hans-CN"}, Chinese},
		{[]string{"ko-KR"}, Korean},
		{[]string{"it-IT", "nl-NL"}, English},
		{nil, English},
	}
	for _, tc := range cases {
		if got := FromPreferred(tc.preferred); got != tc.want {
			t.Errorf("FromPreferred(%v) = %q, want %q", tc.preferred, got, tc.want)
		}
	}
}

func TestAllLocalesPopulatedAndSort(t *testing.T) {
	for _, l := range All {
		s := l.Strings()
		if s.Fix == "" || s.Translate == "" || s.Rewrite == "" || s.Languages[0] == "" || s.Languages[39] == "" {
			t.Fatalf("locale %q has empty required strings", l)
		}
	}
	langs := []string{"Vietnamese", "Arabic", "German", "Amharic"}
	Spanish.SortLanguages(langs, nil)
	if langs[0] != "German" {
		t.Fatalf("expected German (Alemán) first in Spanish, got %v", langs)
	}
}
