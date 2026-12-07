//go:build !darwin

package native

import (
	"context"
	"errors"
	"time"

	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/rich"
	"github.com/iyazerski/fettle/internal/settings"
)

type Rect struct {
	X, Y, W, H float64
}

func (r Rect) Contains(px, py float64) bool {
	return px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H
}

type Line struct {
	Word Rect
	At   int
}

type Copied struct {
	Text string
	Clip rich.Clip
}

type OnDevice struct{}

func (OnDevice) Availability() llm.Availability { return llm.AvailabilityOldMacOS }
func (OnDevice) Stream(context.Context, string, string, func(string)) error {
	return errors.New("on-device model is only available on macOS")
}

type DictationProblem int32

const (
	DictationOK DictationProblem = iota
	DictationSpeechOff
	DictationMicrophoneOff
	DictationUnavailable
	DictationFailed
)

type DictationHandler struct {
	OnWords func(text string, pause bool)
	OnLevel func(level float32)
	OnDone  func()
	OnError func(msg string)
}

type AXApps struct{}
type AXField struct{}
type AXRuns struct{}
type AXWatch struct{}
type AXWaker struct{}

type AXFocus struct {
	PID   int32
	Field *AXField
}

func Init() error                                                       { return nil }
func LoadCredentials() settings.Credentials                             { return settings.Credentials{} }
func SaveCredentials(settings.Credentials, settings.Credentials) error  { return nil }
func CopySelection() (*Copied, bool)                                    { return nil, false }
func Paste(rich.Clip)                                                   {}
func KeepPasteboard()                                                   {}
func EditRTF([]byte, func([]string) bool) []byte                        { return nil }
func AccessibilityTrusted() bool                                        { return false }
func RequestAccessibility() bool                                        { return false }
func OpenAccessibilitySettings()                                        {}
func OpenURL(string)                                                    {}
func PreferredLanguages() []string                                      { return nil }
func ExchangePaths(string, string) error                                { return errors.New("unsupported") }
func TopCenterUnderPointer(float64, float64) (float64, float64, bool)   { return 0, 0, false }
func OverWord(Rect, float64, float64, float64) (float64, float64, bool) { return 0, 0, false }
func ShowUnderlines([]Line)                                             {}
func HideUnderlines()                                                   {}
func HitUnderline(float64, float64) (Line, bool)                        { return Line{}, false }
func StartClickMonitor(func(float64, float64))                          {}
func StopClickMonitor()                                                 {}
func AuthorizeDictation(cb func(DictationProblem))                      { cb(DictationUnavailable) }
func StartDictation(*DictationHandler) DictationProblem                 { return DictationUnavailable }
func StopDictation()                                                    {}
func CancelDictation()                                                  {}
func ConfigurePanel()                                                   {}
func NewAXApps() *AXApps                                                { return &AXApps{} }
func (*AXApps) Close()                                                  {}
func (*AXApps) Focused() (AXFocus, bool)                                { return AXFocus{}, false }
func (*AXField) Clone() *AXField                                        { return nil }
func (*AXField) Close()                                                 {}
func (*AXField) Equal(*AXField) bool                                    { return false }
func (*AXField) IsTextArea() bool                                       { return false }
func (*AXField) OnMessengerSite() bool                                  { return false }
func (*AXField) ReadUTF16(int) ([]uint16, bool)                         { return nil, false }
func (*AXField) Selection() (int, int, bool)                            { return 0, 0, false }
func (*AXField) Visible() (int, int, bool)                              { return 0, 0, false }
func (*AXField) Frame() (Rect, bool)                                    { return Rect{}, false }
func (*AXField) Bounds(int, int) (Rect, bool)                           { return Rect{}, false }
func (*AXField) Select(int, int) bool                                   { return false }
func (*AXField) Runs([]uint16) *AXRuns                                  { return nil }
func (*AXRuns) Bounds(int, int) (Rect, bool)                            { return Rect{}, false }
func (*AXRuns) Close()                                                  {}
func NewAXWatch(int32) *AXWatch                                         { return nil }
func (*AXWatch) TakeChanged() bool                                      { return false }
func (*AXWatch) Close()                                                 {}
func NewAXWaker() *AXWaker                                              { return &AXWaker{} }
func (*AXWaker) Wake()                                                  {}
func (*AXWaker) Close()                                                 {}
func AXWait(time.Duration)                                              {}
