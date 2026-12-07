package ui

import (
	"context"
	"strings"
	"unicode"

	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/hyphens"
	"github.com/iyazerski/fettle/internal/prompts"
)

type StatusKind uint8

const (
	StatusRunning StatusKind = iota
	StatusDone
	StatusStopped
	StatusFailed
)

type Status struct {
	Kind    StatusKind
	Run     uint64
	Cancel  context.CancelFunc
	Text    string
	Changes []diff.Piece
	Copied  bool
	Err     string
}

type Answer struct {
	Action prompts.Action
	Status Status
}

type Draft struct {
	Source      string
	Answer      *Answer
	Notice      string
	ShowChanges bool
	run         uint64
}

func NewDraft() Draft {
	return Draft{ShowChanges: true}
}

func (d *Draft) Reset(text string) {
	d.Cancel()
	d.Source = text
	d.Answer = nil
	d.Notice = ""
}

func (d *Draft) Cancel() uint64 {
	if d.Answer != nil && d.Answer.Status.Kind == StatusRunning {
		if d.Answer.Status.Cancel != nil {
			d.Answer.Status.Cancel()
		}
		d.Answer.Status = Status{Kind: StatusStopped}
	}
	d.run++
	return d.run
}

func (d *Draft) Running(action prompts.Action, run uint64, cancel context.CancelFunc) {
	d.Answer = &Answer{
		Action: action,
		Status: Status{
			Kind:   StatusRunning,
			Run:    run,
			Cancel: cancel,
		},
	}
}

func (d *Draft) Answered(action prompts.Action, st Status) {
	d.Answer = &Answer{Action: action, Status: st}
}

func (d *Draft) Delta(run uint64, chunk string) bool {
	if d.Answer == nil || d.Answer.Status.Kind != StatusRunning || d.Answer.Status.Run != run {
		return false
	}
	d.Answer.Status.Text += chunk
	return true
}

func (d *Draft) Finished(run uint64, st Status) bool {
	if d.Answer == nil || d.Answer.Status.Kind != StatusRunning || d.Answer.Status.Run != run {
		return false
	}
	d.Answer.Status = st
	return true
}

func (d *Draft) Keep(n int, side diff.Kind) bool {
	if d.Answer == nil || d.Answer.Status.Kind != StatusDone {
		return false
	}
	next := diff.Keep(d.Answer.Status.Changes, n, side)
	d.Answer.Status.Changes = next
	d.Answer.Status.Text = diff.Result(next)
	d.Answer.Status.Copied = false
	return true
}

func (d *Draft) Result() (string, bool) {
	if d.Answer == nil || d.Answer.Status.Kind != StatusDone {
		return "", false
	}
	return d.Answer.Status.Text, true
}

func (d *Draft) Fixed() (string, bool) {
	if d.Answer == nil || d.Answer.Action.Kind != prompts.ActionFix || d.Answer.Status.Kind != StatusDone {
		return "", false
	}
	return d.Answer.Status.Text, true
}

func (d *Draft) Translated() bool {
	return d.Answer != nil && d.Answer.Action.Kind == prompts.ActionTranslate
}

func (d *Draft) MarkCopied() {
	if d.Answer != nil && d.Answer.Status.Kind == StatusDone {
		d.Answer.Status.Copied = true
	}
}

// Complete finalizes a streamed model answer: strips trailing whitespace, restores
// hyphens on Fix/Rewrite, and computes the word diff (for Fix/Rewrite).
func Complete(action prompts.Action, source, raw, emptyMsg string) Status {
	cleaned := strings.TrimRightFunc(raw, unicode.IsSpace)
	if cleaned == "" {
		return Status{Kind: StatusFailed, Err: emptyMsg}
	}
	if action.Kind == prompts.ActionFix || action.Kind == prompts.ActionRewrite {
		cleaned = hyphens.Restore(source, cleaned)
	}
	var changes []diff.Piece
	if action.Kind == prompts.ActionFix || action.Kind == prompts.ActionRewrite {
		changes = diff.Words(source, cleaned)
	}
	return Status{
		Kind:    StatusDone,
		Text:    cleaned,
		Changes: changes,
	}
}
