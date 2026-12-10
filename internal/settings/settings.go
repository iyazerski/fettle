package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/prompts"
)

const (
	DefaultAPIBase      = "https://api.openai.com/v1"
	DefaultChatGPTModel = "gpt-6-luna"
)

// Languages lists the 40 supported translation languages (Ethnologue 2026 top 30
// excluding Nigerian Pidgin, plus Belarusian, Polish, Ukrainian, and major Mac markets).
var Languages = [40]string{
	"Amharic",
	"Arabic",
	"Belarusian",
	"Bengali",
	"Chinese (Simplified)",
	"Chinese (Traditional)",
	"Danish",
	"Dutch",
	"English",
	"Finnish",
	"French",
	"German",
	"Gujarati",
	"Hausa",
	"Hebrew",
	"Hindi",
	"Indonesian",
	"Italian",
	"Japanese",
	"Javanese",
	"Kannada",
	"Korean",
	"Marathi",
	"Norwegian",
	"Persian",
	"Polish",
	"Portuguese",
	"Punjabi",
	"Russian",
	"Spanish",
	"Swahili",
	"Swedish",
	"Tagalog",
	"Tamil",
	"Telugu",
	"Thai",
	"Turkish",
	"Ukrainian",
	"Urdu",
	"Vietnamese",
}

type Provider string

const (
	ProviderOnDevice Provider = "on_device"
	ProviderChatGPT  Provider = "chat_gpt"
	ProviderAPI      Provider = "api"
)

var AllProviders = [3]Provider{ProviderOnDevice, ProviderChatGPT, ProviderAPI}

type Appearance string

const (
	AppearanceSystem Appearance = "system"
	AppearanceLight  Appearance = "light"
	AppearanceDark   Appearance = "dark"
)

var AllAppearances = [3]Appearance{AppearanceSystem, AppearanceLight, AppearanceDark}

func (a Appearance) Dark(systemDark bool) bool {
	switch a {
	case AppearanceLight:
		return false
	case AppearanceDark:
		return true
	default:
		return systemDark
	}
}

type ChatGptAuth struct {
	Access    string  `json:"access"`
	Refresh   string  `json:"refresh"`
	ExpiresAt int64   `json:"expires_at"`
	AccountID string  `json:"account_id"`
	Email     *string `json:"email"`
}

func (a *ChatGptAuth) Clone() *ChatGptAuth {
	if a == nil {
		return nil
	}
	cp := *a
	if a.Email != nil {
		e := *a.Email
		cp.Email = &e
	}
	return &cp
}

func (a *ChatGptAuth) Equal(b *ChatGptAuth) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Access != b.Access || a.Refresh != b.Refresh || a.ExpiresAt != b.ExpiresAt || a.AccountID != b.AccountID {
		return false
	}
	if a.Email == nil || b.Email == nil {
		return a.Email == b.Email
	}
	return *a.Email == *b.Email
}

type Credentials struct {
	ChatGPT *ChatGptAuth
	APIKey  string
}

func (c Credentials) Clone() Credentials {
	return Credentials{
		ChatGPT: c.ChatGPT.Clone(),
		APIKey:  c.APIKey,
	}
}

type Settings struct {
	Provider           Provider      `json:"provider"`
	Credentials        Credentials   `json:"-"`
	ChatGPTModel       string        `json:"chatgpt_model"`
	APIBase            string        `json:"api_base"`
	APIModel           string        `json:"api_model"`
	ReasoningEnabled   bool          `json:"reasoning_enabled"`
	Language           string        `json:"language"`
	FavouriteLanguages []string      `json:"favourite_languages"`
	RewriteStyle       prompts.Style `json:"rewrite_style"`
	Shortcut           string        `json:"shortcut"`
	Appearance         Appearance    `json:"appearance"`
	UnderlineMistakes  bool          `json:"underline_mistakes"`
	FixRephrase        bool          `json:"fix_rephrase"`
	FixInstructions    string        `json:"fix_instructions"`
	CustomVocabulary   []string      `json:"custom_vocabulary"`
	MenuBar            bool          `json:"menu_bar"`
	AppLanguage        *string       `json:"app_language"`
	Onboarded          bool          `json:"onboarded"`
}

func Default() Settings {
	return Settings{
		Provider:           ProviderOnDevice,
		ChatGPTModel:       DefaultChatGPTModel,
		APIBase:            DefaultAPIBase,
		Language:           "English",
		FavouriteLanguages: []string{},
		RewriteStyle:       prompts.StyleFormal,
		Shortcut:           appinfo.DefaultShortcut(),
		Appearance:         AppearanceSystem,
		UnderlineMistakes:  false,
		FixRephrase:        true,
		FixInstructions:    "",
		CustomVocabulary:   []string{},
		MenuBar:            true,
		AppLanguage:        nil,
		Onboarded:          false,
	}
}

func (s Settings) Clone() Settings {
	cp := s
	cp.Credentials = s.Credentials.Clone()
	cp.FavouriteLanguages = slices.Clone(s.FavouriteLanguages)
	cp.CustomVocabulary = slices.Clone(s.CustomVocabulary)
	if s.AppLanguage != nil {
		v := *s.AppLanguage
		cp.AppLanguage = &v
	}
	return cp
}

func HomeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return os.Getenv("HOME")
	}
	return h
}

func DefaultPath() string {
	return filepath.Join(HomeDir(), "Library", "Application Support", appinfo.Name(), "settings.json")
}

func Load(path string) Settings {
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "reading %s: %v\n", path, err)
		}
		return Default()
	}
	s := Default()
	if err := json.Unmarshal(data, &s); err != nil {
		fmt.Fprintf(os.Stderr, "parsing %s: %v\n", path, err)
		return Default()
	}
	if s.FavouriteLanguages == nil {
		s.FavouriteLanguages = []string{}
	}
	if s.CustomVocabulary == nil {
		s.CustomVocabulary = []string{}
	}
	return s
}

func (s Settings) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating settings dir: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding settings: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	tmpName := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	success = true
	return nil
}

func (s Settings) Model() (string, bool) {
	switch s.Provider {
	case ProviderOnDevice:
		return "", false
	case ProviderChatGPT:
		return s.ChatGPTModel, true
	case ProviderAPI:
		return s.APIModel, true
	default:
		return "", false
	}
}

func (s *Settings) SetModel(model string) bool {
	switch s.Provider {
	case ProviderChatGPT:
		if s.ChatGPTModel == model {
			return false
		}
		s.ChatGPTModel = model
		return true
	case ProviderAPI:
		if s.APIModel == model {
			return false
		}
		s.APIModel = model
		return true
	default:
		return false
	}
}

func (s Settings) IsFavourite(lang string) bool {
	return slices.Contains(s.FavouriteLanguages, lang)
}

func (s *Settings) ToggleFavourite(lang string) {
	if s.IsFavourite(lang) {
		s.FavouriteLanguages = slices.DeleteFunc(s.FavouriteLanguages, func(l string) bool {
			return l == lang
		})
	} else {
		s.FavouriteLanguages = append(s.FavouriteLanguages, lang)
	}
}

func (s Settings) PartitionLanguages() (favourites, rest []string) {
	for _, l := range Languages {
		if s.IsFavourite(l) {
			favourites = append(favourites, l)
		} else {
			rest = append(rest, l)
		}
	}
	return favourites, rest
}

// AddVocabulary parses comma- or newline-separated terms and prepends any new
// entries (deduplicated case-insensitively).
func (s *Settings) AddVocabulary(raw string) bool {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	})
	var added []string
	for _, p := range parts {
		word := strings.TrimSpace(p)
		if word == "" {
			continue
		}
		if slices.ContainsFunc(s.CustomVocabulary, func(existing string) bool {
			return strings.EqualFold(existing, word)
		}) || slices.ContainsFunc(added, func(existing string) bool {
			return strings.EqualFold(existing, word)
		}) {
			continue
		}
		added = append(added, strings.Clone(word))
	}
	if len(added) == 0 {
		return false
	}
	s.CustomVocabulary = append(added, s.CustomVocabulary...)
	return true
}

func (s *Settings) RemoveVocabulary(word string) bool {
	before := len(s.CustomVocabulary)
	s.CustomVocabulary = slices.DeleteFunc(s.CustomVocabulary, func(w string) bool {
		return w == word
	})
	return len(s.CustomVocabulary) != before
}
