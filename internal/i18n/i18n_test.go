package i18n

import (
	"reflect"
	"strings"
	"testing"
)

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
	english := reflect.ValueOf(English.Strings()).Elem()
	for _, l := range All {
		s := l.Strings()
		v := reflect.ValueOf(s).Elem()
		typ := v.Type()
		for i := range v.NumField() {
			f := v.Field(i)
			switch f.Kind() {
			case reflect.String:
				if strings.Count(f.String(), "{}") != strings.Count(english.Field(i).String(), "{}") {
					t.Errorf("locale %q has mismatched placeholders in %s", l, typ.Field(i).Name)
				}
				if f.String() == "" {
					t.Fatalf("locale %q has empty field %s", l, typ.Field(i).Name)
				}
			case reflect.Array:
				for j := range f.Len() {
					if f.Index(j).String() == "" {
						t.Fatalf("locale %q has empty %s[%d]", l, typ.Field(i).Name, j)
					}
				}
			}
		}
	}
	langs := []string{"Vietnamese", "Arabic", "German", "Amharic"}
	Spanish.SortLanguages(langs)
	if langs[0] != "German" {
		t.Fatalf("expected German (Alemán) first in Spanish, got %v", langs)
	}
}
