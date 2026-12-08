package native

import "github.com/iyazerski/fettle/internal/rich"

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

type DictationProblem int32

const (
	DictationOK            DictationProblem = 0
	DictationSpeechOff     DictationProblem = 1
	DictationMicrophoneOff DictationProblem = 2
	DictationUnavailable   DictationProblem = 3
	DictationFailed        DictationProblem = 4
)

type DictationHandler struct {
	OnWords func(text string, pause bool)
	OnLevel func(level float32)
	OnDone  func()
	OnError func(msg string)
}
