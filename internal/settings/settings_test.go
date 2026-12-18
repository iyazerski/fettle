package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/prompts"
)

func TestSettingsPersistPrivatelyWithoutCredentials(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "settings.json")

	if got := Load(path); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("missing file: got %+v, want default", got)
	}

	s := Default()
	s.Provider = ProviderAPI
	s.APIModel = "gpt-x"
	s.ReasoningEnabled = true
	s.DictationEnabled = true
	s.FixRephrase = false
	s.FixInstructions = "Use British spelling"
	s.AddVocabulary("Fettle, mygo\nFettle")
	s.RewriteStyle = prompts.StyleShorter
	s.Credentials = Credentials{
		APIKey: "sk-secret",
		ChatGPT: &ChatGptAuth{
			Access:    "access-secret",
			Refresh:   "refresh-secret",
			AccountID: "acct",
		},
	}
	if err := s.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), "secret") {
		t.Fatalf("credentials leaked into settings.json: %s", raw)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode = %o, want 600", mode)
	}

	want := s.Clone()
	want.Credentials = Credentials{}
	if got := Load(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", got, want)
	}

	if err := os.WriteFile(path, []byte(`{"provider":"api","api_base":"http://x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := Load(path)
	if loaded.APIBase != "http://x" || loaded.Shortcut != appinfo.DefaultShortcut() || !loaded.MenuBar || !loaded.FixRephrase || loaded.DictationEnabled || loaded.CustomVocabulary == nil {
		t.Fatalf("partial load failed: %+v", loaded)
	}

	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(path); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("corrupt load: got %+v", got)
	}
}

func TestVocabularyAddAndRemove(t *testing.T) {
	s := Default()
	s.CustomVocabulary = []string{"existing"}
	if !s.AddVocabulary(" Fettle , mygo \n fettle \r EXISTING ") {
		t.Fatal("expected AddVocabulary to report change")
	}
	want := []string{"Fettle", "mygo", "existing"}
	if !slices.Equal(s.CustomVocabulary, want) {
		t.Fatalf("got %v, want %v", s.CustomVocabulary, want)
	}
	if s.AddVocabulary("MYGO, , ") {
		t.Fatal("expected duplicate/blank input to report no change")
	}
	if !s.RemoveVocabulary("Fettle") || !slices.Equal(s.CustomVocabulary, []string{"mygo", "existing"}) {
		t.Fatalf("after remove: %v", s.CustomVocabulary)
	}
}
