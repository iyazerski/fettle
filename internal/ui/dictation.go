package ui

import (
	"context"
	"strings"
	"time"

	"github.com/iyazerski/fettle/internal/dictation"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/prompts"
)

type DictationKind uint8

const (
	DictationNone DictationKind = iota
	DictationAsking
	DictationListening
	DictationWriting
)

type DictationState struct {
	Kind       DictationKind
	Ticket     Ticket
	Stopping   bool
	StartedAt  time.Time
	Took       time.Duration
	Levels     []float32
	Transcript dictation.Transcript
	Words      string
	TimerStop  chan struct{}
	StopTimer  *time.Timer
	WriteStop  context.CancelFunc
}

// --- Dictation ---

func (s *State) Dictate() {
	switch s.Dict.Kind {
	case DictationListening:
		s.stopDictation()
	case DictationAsking, DictationWriting:
		return
	default:
		tk := NewTicket()
		s.Dict = DictationState{Kind: DictationAsking, Ticket: tk}
		s.Draft.Notice = ""
		s.bump()
		s.bumpDict()
		native.AuthorizeDictation(func(prob native.DictationProblem) {
			s.post(func() { s.dictationAuthorized(tk, prob) })
		})
	}
}

func (s *State) dictationAuthorized(tk Ticket, prob native.DictationProblem) {
	if s.Dict.Kind != DictationAsking || s.Dict.Ticket != tk {
		return
	}
	if prob != native.DictationOK {
		s.Dict = DictationState{}
		s.Draft.Notice = s.dictationProblemText(prob, "")
		s.bump()
		s.bumpDict()
		return
	}
	stopCh := make(chan struct{})
	s.Dict = DictationState{
		Kind:      DictationListening,
		Ticket:    tk,
		StartedAt: time.Now(),
		Levels:    make([]float32, levelsKept),
		TimerStop: stopCh,
	}
	// The audio tap must not wait on the UI thread while it stops the engine.
	levels := make(chan float32, 1)
	prob = native.StartDictation(&native.DictationHandler{
		OnWords: func(text string, pause bool) {
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				s.Dict.Words = s.Dict.Transcript.Take(text, pause)
			})
		},
		OnLevel: func(level float32) {
			select {
			case levels <- level:
			default:
			}
		},
		OnDone: func() {
			s.post(func() { s.finishDictation(tk) })
		},
		OnError: func(msg string) {
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				s.cancelDictation()
				s.Draft.Notice = s.dictationProblemText(native.DictationFailed, msg)
				s.bump()
			})
		},
	})
	if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
		return
	}
	if prob != native.DictationOK {
		s.stopDictationTimers()
		s.Dict = DictationState{}
		s.Draft.Notice = s.dictationProblemText(prob, "")
		s.bump()
		s.bumpDict()
		return
	}
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case level := <-levels:
				s.post(func() {
					if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
						return
					}
					copy(s.Dict.Levels, s.Dict.Levels[1:])
					s.Dict.Levels[len(s.Dict.Levels)-1] = level
					s.bumpDict()
				})
			case <-ticker.C:
				s.post(func() {
					if s.Dict.Kind == DictationListening && s.Dict.Ticket == tk {
						s.bumpDict()
					}
				})
			}
		}
	}()
	s.bump()
	s.bumpDict()
}

func (s *State) stopDictationTimers() {
	if s.Dict.TimerStop != nil {
		close(s.Dict.TimerStop)
		s.Dict.TimerStop = nil
	}
	if s.Dict.StopTimer != nil {
		s.Dict.StopTimer.Stop()
		s.Dict.StopTimer = nil
	}
}

func (s *State) stopDictation() {
	if s.Dict.Kind != DictationListening || s.Dict.Stopping {
		return
	}
	tk := s.Dict.Ticket
	s.Dict.Stopping = true
	s.stopDictationTimers()
	s.Dict.Took = time.Since(s.Dict.StartedAt)
	// Fallback timeout in case SFSpeechRecognizer never emits isFinal.
	s.Dict.StopTimer = time.AfterFunc(1500*time.Millisecond, func() {
		s.post(func() { s.finishDictation(tk) })
	})
	s.bump()
	s.bumpDict()
	native.StopDictation()
}

func (s *State) finishDictation(tk Ticket) {
	if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
		return
	}
	s.stopDictationTimers()
	took := s.Dict.Took
	if took == 0 {
		took = time.Since(s.Dict.StartedAt)
	}
	words := strings.TrimSpace(s.Dict.Words)
	levels := s.Dict.Levels
	if words == "" {
		s.Dict = DictationState{}
		s.bump()
		s.bumpDict()
		return
	}
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.appendDictated(words)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Dict = DictationState{
		Kind:      DictationWriting,
		Ticket:    tk,
		Took:      took,
		Levels:    levels,
		WriteStop: cancel,
	}
	s.bump()
	s.bumpDict()

	ask := llm.Ask{
		System: prompts.Dictation(s.Settings.CustomVocabulary),
		Text:   words,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	go func() {
		defer cancel()
		var out strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(d string) { out.WriteString(d) })
		finalText := strings.TrimSpace(out.String())
		if err != nil || finalText == "" {
			finalText = words
		}
		s.post(func() {
			if s.Dict.Kind != DictationWriting || s.Dict.Ticket != tk {
				return
			}
			s.appendDictated(finalText)
		})
	}()
}

func (s *State) appendDictated(text string) {
	s.Dict = DictationState{}
	joined := dictation.Join(s.SourceSig.Get(), text)
	s.Draft.Source = joined
	s.SourceSig.Set(joined)
	s.bump()
	s.bumpDict()
}

func (s *State) cancelDictation() {
	s.stopDictationTimers()
	if s.Dict.WriteStop != nil {
		s.Dict.WriteStop()
	}
	if s.Dict.Kind == DictationListening {
		native.CancelDictation()
	}
	s.Dict = DictationState{}
	s.bumpDict()
}

func (s *State) dictationProblemText(prob native.DictationProblem, msg string) string {
	t := s.T()
	switch prob {
	case native.DictationSpeechOff:
		return t.SpeechOff
	case native.DictationMicrophoneOff:
		return t.MicrophoneOff
	case native.DictationUnavailable:
		return t.SpeechUnavailable
	default:
		if msg != "" {
			return i18n.Fill(t.DictationFailed, msg)
		}
		return t.SpeechUnavailable
	}
}
