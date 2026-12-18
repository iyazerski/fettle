// Package i18n holds localized UI strings for Fettle's 12 supported interface languages.
// Prompts sent to AI models always stay in English.
package i18n

import (
	"fmt"
	"slices"
	"strings"

	"github.com/iyazerski/fettle/internal/prompts"
	"github.com/iyazerski/fettle/internal/settings"
)

type Locale string

const (
	English    Locale = "english"
	Spanish    Locale = "spanish"
	Chinese    Locale = "chinese"
	Hindi      Locale = "hindi"
	French     Locale = "french"
	Russian    Locale = "russian"
	Arabic     Locale = "arabic"
	Portuguese Locale = "portuguese"
	German     Locale = "german"
	Japanese   Locale = "japanese"
	Polish     Locale = "polish"
	Korean     Locale = "korean"
)

var All = [12]Locale{
	English,
	Spanish,
	Chinese,
	Hindi,
	French,
	Russian,
	Arabic,
	Portuguese,
	German,
	Japanese,
	Polish,
	Korean,
}

type localeInfo struct {
	name, code string
	text       *Strings
}

var locales = map[Locale]localeInfo{
	English:    {"English", "en", &stringsEN},
	Spanish:    {"Español", "es", &stringsES},
	Chinese:    {"中文", "zh", &stringsZH},
	Hindi:      {"हिन्दी", "hi", &stringsHI},
	French:     {"Français", "fr", &stringsFR},
	Russian:    {"Русский", "ru", &stringsRU},
	Arabic:     {"العربية", "ar", &stringsAR},
	Portuguese: {"Português", "pt", &stringsPT},
	German:     {"Deutsch", "de", &stringsDE},
	Japanese:   {"日本語", "ja", &stringsJA},
	Polish:     {"Polski", "pl", &stringsPL},
	Korean:     {"한국어", "ko", &stringsKO},
}

func (l Locale) info() localeInfo {
	if info, ok := locales[l]; ok {
		return info
	}
	return locales[English]
}

func (l Locale) NativeName() string { return l.info().name }
func (l Locale) Strings() *Strings  { return l.info().text }

func FromPreferred(preferred []string) Locale {
	for _, tag := range preferred {
		code := tag
		if i := strings.IndexAny(tag, "-_"); i >= 0 {
			code = tag[:i]
		}
		code = strings.ToLower(code)
		for _, l := range All {
			if locales[l].code == code {
				return l
			}
		}
	}
	return English
}

// SortLanguages sorts language keys by their localized display names.
func (l Locale) SortLanguages(languages []string) {
	t := l.Strings()
	slices.SortFunc(languages, func(a, b string) int {
		return strings.Compare(strings.ToLower(t.Language(a)), strings.ToLower(t.Language(b)))
	})
}

type Strings struct {
	Text                string
	Placeholder         string
	Clear               string
	Dictate             string
	StopDictating       string
	Dictation           string
	EnableDictation     string
	DictationHint       string
	DictationRequires   string
	DictationProgress   string
	DictationSetupErr   string
	MicrophoneOff       string
	MicUnavailable      string
	DictationFailed     string
	Back                string
	Settings            string
	Pin                 string
	Unpin               string
	Hide                string
	Fix                 string
	Stop                string
	Translate           string
	TranslationLanguage string
	RewriteStyle        string
	AddFavourite        string
	RemoveFavourite     string
	Fixing              string
	Fixed               string
	Translating         string
	Translation         string
	Rewrite             string
	Rewriting           string
	Rewritten           string
	Styles              [4]string
	ShowChanges         string
	Thinking            string
	NothingToFix        string
	Copy                string
	Cut                 string
	Paste               string
	Copied              string
	Replace             string
	KeepOriginal        string
	KeepChange          string
	ReplaceHelp         string
	NoText              string
	TextMoved           string
	Stopped             string
	EmptyAnswer         string
	SaveFailed          string
	MissingSignIn       string
	MissingAPIURL       string
	MissingModel        string
	Model               string
	ChatGPTPlan         string
	CompatibleAPI       string
	OnDevice            string
	OnDeviceReady       string
	OnDeviceOldMacOS    string
	OnDeviceNotEligible string
	OnDeviceTurnedOff   string
	OnDeviceNotReady    string
	OpenSettings        string
	TooLong             string
	UnsupportedLanguage string
	Declined            string
	WelcomeTitle        string
	WelcomeBody         string
	GetStarted          string
	Next                string
	ModelTitle          string
	OnDeviceBody        string
	ChatGPTBody         string
	APIBody             string
	AccessTitle         string
	AccessBody          string
	DoneTitle           string
	DoneBody            string
	TryIt               string
	Done                string
	Sample              string
	Reasoning           string
	ReasoningHint       string
	General             string
	Appearance          string
	Appearances         [3]string
	AppLanguage         string
	SystemLanguage      string
	Shortcut            string
	OpenFettle          string
	Underline           string
	UnderlineHint       string
	Writing             string
	Vocabulary          string
	CustomVocabulary    string
	About               string
	FixRephrase         string
	FixRephraseHint     string
	ExtraRules          string
	Optional            string
	ExtraRulesExample   string
	VocabHint           string
	VocabPlaceholder    string
	VocabFilter         string
	VocabEmpty          string
	VocabNoMatches      string
	Add                 string
	RemoveWord          string
	MoreWords           string
	Author              string
	License             string
	SourceCode          string
	StartAtLogin        string
	MenuBar             string
	Accessibility       string
	Allowed             string
	Allow               string
	AllowHelp           string
	CheckAgain          string
	AccessibilityNeeded string
	MadeBy              string
	BuyCoffee           string
	MITLicense          string
	Notices             string
	Version             string
	SoftwareUpdates     string
	CheckUpdates        string
	Checking            string
	UpToDate            string
	UpdateTo            string
	UpdateHelp          string
	Updating            string
	Quit                string
	FinishSignIn        string
	Cancel              string
	SignedInAs          string
	ChatGPTUser         string
	SignOut             string
	SignIn              string
	APIURL              string
	APIKey              string
	APIKeyPlaceholder   string
	LoadingModels       string
	ChooseModel         string
	TryAgain            string
	NoModels            string
	ListModelsFailed    string
	ShortcutBroken      string
	ShortcutFailed      string
	CheckFailed         string
	UpdateFailed        string
	Languages           [40]string
}

func (s *Strings) Style(style prompts.Style) string {
	return s.Styles[style.Index()]
}

func (s *Strings) Language(lang string) string {
	if i, ok := slices.BinarySearch(settings.Languages[:], lang); ok {
		return s.Languages[i]
	}
	return "?"
}

// Fill replaces the first "{}" placeholder in template with value.
func Fill(template string, value any) string {
	return strings.Replace(template, "{}", fmt.Sprint(value), 1)
}
