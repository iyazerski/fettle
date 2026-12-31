package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/iyazerski/fettle/internal/dictation"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/native"
)

type speechState struct {
	client        *dictation.Client
	supported     bool
	cancel        context.CancelFunc
	progress      int
	ready, failed bool
}

func (s *State) ToggleDictation(on bool) {
	if !s.speech.supported || on == s.Settings.DictationEnabled {
		return
	}
	s.Settings.DictationEnabled = on
	s.DictationSig.Set(on)
	s.save()
	if on {
		s.prepareSpeech()
	} else {
		s.stopSpeech()
	}
	s.bump()
}

func (s *State) prepareSpeech() {
	if !s.speech.supported {
		return
	}
	// Installation must be able to exit while the main thread waits for it
	// on disable or quit. Post progress separately so cancellation never waits on the UI.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.speech.cancel = func() {
		cancel()
		<-done
	}
	client := s.speech.client
	progress := make(chan int, 1)
	var err error
	go func() {
		defer close(done)
		defer close(progress)
		err = client.Install(ctx, func(percent int) {
			select {
			case progress <- percent:
			case <-ctx.Done():
			}
		})
	}()
	go func() {
		defer cancel()
		for percent := range progress {
			s.post(func() {
				if ctx.Err() == nil {
					s.speech.progress = percent
					s.bump()
				}
			})
		}
		s.post(func() {
			if ctx.Err() != nil {
				return
			}
			s.speech.cancel = nil
			s.speech.ready = err == nil
			s.speech.failed = err != nil
			if s.speech.ready {
				s.DictationNote.Set(false)
			}
			s.bump()
		})
	}()
}

func (s *State) stopSpeech() {
	s.cancelDictation()
	if s.speech.cancel != nil {
		s.speech.cancel()
	}
	s.speech.client.Close()
	s.speech = speechState{client: s.speech.client, supported: s.speech.supported}
}

func (s *State) dictationHint() string {
	t := s.T()
	switch {
	case !s.speech.supported:
		return t.DictationRequires
	case !s.Settings.DictationEnabled:
		return t.DictationHint
	case s.speech.failed:
		return t.DictationSetupErr
	case s.speech.ready:
		return t.OnDeviceReady
	default:
		return i18n.Fill(t.DictationProgress, s.speech.progress)
	}
}

type DictationKind uint8

const (
	DictationNone DictationKind = iota
	DictationAsking
	DictationListening
	DictationWriting
)

type DictationState struct {
	Kind      DictationKind
	Ticket    Ticket
	StartedAt time.Time
	Took      time.Duration
	Levels    []float32
	cancel    context.CancelFunc
}

func (s *State) Dictate() {
	switch s.Dict.Kind {
	case DictationListening:
		s.stopDictation()
		return
	case DictationAsking, DictationWriting:
		return
	}
	if !s.Settings.DictationEnabled || !s.speech.ready {
		s.DictationNote.Set(!s.DictationNote.Peek())
		return
	}
	s.Draft.Notice = ""
	tk := NewTicket()
	s.Dict = DictationState{Kind: DictationAsking, Ticket: tk}
	s.bump()
	native.AuthorizeDictation(func(prob native.DictationProblem) {
		s.post(func() { s.dictationAuthorized(tk, prob) })
	})
}

func (s *State) dictationAuthorized(tk Ticket, prob native.DictationProblem) {
	if s.Dict.Kind != DictationAsking || s.Dict.Ticket != tk {
		return
	}
	// Never block the audio tap on the UI thread, which also stops the engine.
	levels := make(chan float32, 1)
	full := make(chan struct{}, 1)
	if prob == native.DictationOK {
		prob = native.StartDictation(func(level float32, limit bool) {
			select {
			case levels <- level:
			default:
			}
			if limit {
				select {
				case full <- struct{}{}:
				default:
				}
			}
		})
	}
	if prob != native.DictationOK {
		s.Dict = DictationState{}
		s.Draft.Notice = s.T().MicUnavailable
		if prob == native.DictationMicrophoneOff {
			s.Draft.Notice = s.T().MicrophoneOff
		}
		s.bump()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.Dict = DictationState{
		Kind:      DictationListening,
		Ticket:    tk,
		StartedAt: time.Now(),
		Levels:    make([]float32, levelsKept),
		cancel:    cancel,
	}
	s.bump()

	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			var level float32
			var update, stop bool
			select {
			case <-ctx.Done():
				return
			case <-full:
				stop = true
			case level = <-levels:
				update = true
			case <-ticker.C:
			}
			s.post(func() {
				if s.Dict.Kind != DictationListening || s.Dict.Ticket != tk {
					return
				}
				if stop || time.Since(s.Dict.StartedAt) >= dictation.MaxDuration {
					s.stopDictation()
					return
				}
				if update {
					copy(s.Dict.Levels, s.Dict.Levels[1:])
					s.Dict.Levels[len(s.Dict.Levels)-1] = level
				}
				s.bumpDict()
			})
		}
	}()
}

func (s *State) stopDictation() {
	s.Dict.Took = time.Since(s.Dict.StartedAt)
	s.Dict.Kind = DictationWriting
	s.Dict.cancel()
	audio := native.StopDictation()
	ctx, cancel := context.WithCancel(context.Background())
	s.Dict.cancel = cancel
	s.bump()

	tk := s.Dict.Ticket
	client := s.speech.client
	vocabulary := slices.Clone(s.Settings.CustomVocabulary)
	go func() {
		defer cancel()
		text, err := client.Transcribe(ctx, audio, vocabulary)
		text = strings.TrimSpace(text)
		s.post(func() {
			if s.Dict.Ticket != tk {
				return
			}
			s.cancelDictation()
			if err != nil {
				s.Draft.Notice = s.T().DictationFailed
			} else if text != "" {
				joined := dictation.Join(s.SourceSig.Peek(), text)
				s.Draft.Source = joined
				s.SourceSig.Set(joined)
			}
			s.bump()
		})
	}()
}

func (s *State) cancelDictation() {
	s.DictationNote.Set(false)
	if s.Dict.cancel != nil {
		s.Dict.cancel()
	}
	if s.Dict.Kind == DictationListening {
		native.StopDictation()
	}
	s.Dict = DictationState{}
}
