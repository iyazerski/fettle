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

func (l Locale) NativeName() string {
	switch l {
	case English:
		return "English"
	case Spanish:
		return "Español"
	case Chinese:
		return "中文"
	case Hindi:
		return "हिन्दी"
	case French:
		return "Français"
	case Russian:
		return "Русский"
	case Arabic:
		return "العربية"
	case Portuguese:
		return "Português"
	case German:
		return "Deutsch"
	case Japanese:
		return "日本語"
	case Polish:
		return "Polski"
	case Korean:
		return "한국어"
	default:
		return "English"
	}
}

func (l Locale) code() string {
	switch l {
	case English:
		return "en"
	case Spanish:
		return "es"
	case Chinese:
		return "zh"
	case Hindi:
		return "hi"
	case French:
		return "fr"
	case Russian:
		return "ru"
	case Arabic:
		return "ar"
	case Portuguese:
		return "pt"
	case German:
		return "de"
	case Japanese:
		return "ja"
	case Polish:
		return "pl"
	case Korean:
		return "ko"
	default:
		return "en"
	}
}

func FromPreferred(preferred []string) Locale {
	for _, tag := range preferred {
		code := tag
		if i := strings.IndexAny(tag, "-_"); i >= 0 {
			code = tag[:i]
		}
		code = strings.ToLower(code)
		for _, l := range All {
			if l.code() == code {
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

func (l Locale) Strings() *Strings {
	switch l {
	case English:
		return &stringsEN
	case Spanish:
		return &stringsES
	case Chinese:
		return &stringsZH
	case Hindi:
		return &stringsHI
	case French:
		return &stringsFR
	case Russian:
		return &stringsRU
	case Arabic:
		return &stringsAR
	case Portuguese:
		return &stringsPT
	case German:
		return &stringsDE
	case Japanese:
		return &stringsJA
	case Polish:
		return &stringsPL
	case Korean:
		return &stringsKO
	default:
		return &stringsEN
	}
}

type Strings struct {
	Text                string
	Placeholder         string
	Clear               string
	Dictate             string
	StopDictating       string
	SpeechOff           string
	MicrophoneOff       string
	SpeechUnavailable   string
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
	OpenSystemSettings  string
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
	FixModeNatural      string
	FixModeStrict       string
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
