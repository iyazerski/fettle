package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/prompts"
	"github.com/iyazerski/fettle/internal/rich"
)

func (s *State) KeepChange(n int, side diff.Kind) {
	if s.Draft.Keep(n, side) {
		s.bumpAnswer()
	}
}

func (s *State) CopyResult() {
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	if s.copyToClipboard != nil {
		s.copyToClipboard(text)
	}
	s.Draft.MarkCopied()
	s.bumpAnswer()
}

func (s *State) ReplaceResult() {
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	switch s.Origin.Kind {
	case OriginUnderline:
		if s.Origin.Underline != nil && s.Checker.Locate(*s.Origin.Underline) {
			return
		}
		s.Draft.Notice = s.T().TextMoved
		s.bump()
	default:
		copied := s.Origin.Selection
		s.Origin = Origin{}
		s.Hide()
		go func() {
			var clip rich.Clip
			if copied != nil {
				clip = rich.Replacement(copied.Clip, copied.Text, text, native.EditRTF)
			} else {
				clip = rich.PlainClip(text)
			}
			time.Sleep(pasteDelay)
			native.Paste(clip)
		}()
	}
}

func (s *State) targetLocated(opened Ticket, found bool) {
	if s.Origin.Kind != OriginUnderline || s.Origin.Underline == nil || s.Origin.Underline.Opened != opened {
		return
	}
	if s.Win == nil || !s.Win.IsVisible() {
		return
	}
	if !found {
		s.Draft.Notice = s.T().TextMoved
		s.bump()
		return
	}
	text, ok := s.Draft.Result()
	if !ok {
		return
	}
	if fixed, ok := s.Draft.Fixed(); ok {
		s.Checker.LearnFine(fixed)
	}
	s.Hide()
	s.Checker.Replace(text)
}

func (s *State) clickedElsewhere(x, y float64) {
	if s.Win != nil && s.Win.IsVisible() {
		s.closePicker()
		s.Blurred()
	} else if !s.Capturing {
		s.Checker.Clicked(x, y)
	}
}

func (s *State) underlineOpened(target Target, fix *Fix) {
	if (s.Win != nil && s.Win.IsVisible()) || s.Capturing {
		return
	}
	tCopy := target
	s.showText(Origin{Kind: OriginUnderline, Underline: &tCopy})
	if fix != nil {
		s.Draft.Answered(prompts.Fix(), Status{
			Kind:    StatusDone,
			Text:    fix.Text,
			Changes: fix.Changes,
		})
		s.bumpAnswer()
	} else {
		s.StartAction(prompts.Fix())
	}
}

// --- LLM Actions & Streaming ---

func (s *State) promptOptions() prompts.Options {
	return prompts.Options{
		Language:     s.Settings.Language,
		Rephrase:     s.Settings.FixRephrase,
		Vocabulary:   s.Settings.CustomVocabulary,
		Instructions: s.Settings.FixInstructions,
	}
}

func (s *State) StartAction(action prompts.Action) {
	s.closePicker()
	s.Draft.Source = s.SourceSig.Get()
	t := s.T()
	if strings.TrimSpace(s.Draft.Source) == "" {
		s.Draft.Notice = t.NoText
		s.bump()
		return
	}
	s.Draft.Notice = ""
	run := s.Draft.Cancel()
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.Draft.Answered(action, Status{Kind: StatusFailed, Err: missingMsg(t, miss)})
		s.bump()
		s.bumpAnswer()
		return
	}
	ask := llm.Ask{
		System: prompts.System(action, s.promptOptions()),
		Text:   s.Draft.Source,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Draft.Running(action, run, cancel)
	s.bump()
	s.bumpAnswer()

	go func() {
		defer cancel()
		var streamed strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(delta string) {
			streamed.WriteString(delta)
			s.post(func() {
				if s.Draft.Delta(run, delta) {
					s.bumpAnswer()
				}
			})
		})
		var st Status
		if err != nil {
			if ref, ok := errors.AsType[llm.RefusalError](err); ok {
				st = Status{Kind: StatusFailed, Err: refusalMsg(t, ref.Kind)}
			} else if errors.Is(err, context.Canceled) {
				return
			} else {
				st = Status{Kind: StatusFailed, Err: err.Error()}
			}
		} else {
			st = Complete(action, ask.Text, streamed.String(), t.EmptyAnswer)
		}
		s.post(func() {
			s.runFinished(run, st)
		})
	}()
}

func (s *State) runFinished(run uint64, st Status) {
	if !s.Draft.Finished(run, st) {
		return
	}
	if s.Origin.Kind == OriginUnderline && s.Origin.Underline != nil &&
		s.Draft.Source == s.Origin.Underline.Text &&
		s.Draft.Answer != nil &&
		s.Draft.Answer.Action.Kind == prompts.ActionFix &&
		s.Draft.Answer.Status.Kind == StatusDone {
		s.Checker.Learn(*s.Origin.Underline, Fix{
			Text:    s.Draft.Answer.Status.Text,
			Changes: s.Draft.Answer.Status.Changes,
		})
	}
	s.bumpAnswer()
}

func (s *State) Stop() {
	s.Draft.Cancel()
	s.bumpAnswer()
}

func (s *State) proofread(c Check) {
	backend, model, miss := llm.BackendWithModel(s.Settings, s.OnDevice)
	if miss.Kind != llm.MissingNone {
		s.Checker.Skip(c.ID)
		return
	}
	ask := llm.Ask{
		System: prompts.System(prompts.Fix(), s.promptOptions()),
		Text:   c.Text,
		Model:  model,
		Effort: llm.EffortFor(s.Settings.ReasoningEnabled),
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Checker.Asking(c.ID, cancel)
	go func() {
		defer cancel()
		var out strings.Builder
		err := s.streamWithRefresh(ctx, backend, ask, func(d string) { out.WriteString(d) })
		var fix *Fix
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				fmt.Fprintf(os.Stderr, "checking a paragraph: %v\n", err)
			}
		} else {
			st := Complete(prompts.Fix(), ask.Text, out.String(), "")
			if st.Kind == StatusDone {
				fix = &Fix{Text: st.Text, Changes: st.Changes}
			}
		}
		s.post(func() {
			s.Checker.Finished(c.ID, c.Units, fix)
		})
	}()
}

func (s *State) freshBackend(ctx context.Context, b llm.Backend) (llm.Backend, error) {
	if b.Kind != llm.BackendChatGPT || b.ChatGPT == nil || !llm.ChatGPTExpiring(b.ChatGPT) {
		return b, nil
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshedAuth != nil && s.refreshedFrom == b.ChatGPT.Refresh && !llm.ChatGPTExpiring(s.refreshedAuth) {
		b.ChatGPT = s.refreshedAuth.Clone()
		return b, nil
	}
	oldRefresh := b.ChatGPT.Refresh
	refreshed, err := llm.ChatGPTRefresh(ctx, s.HTTP, b.ChatGPT)
	if err != nil {
		return llm.Backend{}, err
	}
	s.refreshedFrom = oldRefresh
	s.refreshedAuth = refreshed.Clone()
	b.ChatGPT = refreshed
	authCopy := refreshed.Clone()
	s.post(func() {
		if s.Settings.Credentials.ChatGPT != nil && s.Settings.Credentials.ChatGPT.Refresh == oldRefresh {
			s.Settings.Credentials.ChatGPT = authCopy
			s.save()
		}
	})
	return b, nil
}

func (s *State) streamWithRefresh(ctx context.Context, b llm.Backend, ask llm.Ask, onDelta func(string)) error {
	b, err := s.freshBackend(ctx, b)
	if err != nil {
		return err
	}
	return b.Stream(ctx, s.HTTP, ask, onDelta)
}

func (s *State) SetLanguage(lang string) {
	s.closePicker()
	s.Settings.Language = lang
	s.save()
	s.bump()
	s.StartAction(prompts.Translate())
}

func (s *State) ToggleFavourite(lang string) {
	s.Settings.ToggleFavourite(lang)
	s.save()
	s.bump()
}

func (s *State) SetStyle(st prompts.Style) {
	s.closePicker()
	s.Settings.RewriteStyle = st
	s.save()
	s.bump()
	s.StartAction(prompts.Rewrite(st))
}
