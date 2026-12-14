package ui

import (
	"context"
	"runtime"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/native"
)

const (
	checkerTick       = 300 * time.Millisecond
	checkerIdle       = 1200 * time.Millisecond
	checkerQuitWait   = 500 * time.Millisecond
	checkerMaxPara    = 4000
	checkerMaxFixes   = 256
	checkerMaxText    = 100_000
	checkerMaxLines   = 40
	checkerMaxLookups = 60
	checkerRecent     = 8
)

var nextTicket atomic.Uint64

type Ticket uint64

func NewTicket() Ticket { return Ticket(nextTicket.Add(1)) }

type Fix struct {
	Text    string
	Changes []diff.Piece
}

type Check struct {
	Context context.Context
	ID      uint64
	Units   []uint16
	Text    string
}

type Target struct {
	Opened Ticket
	Text   string
	Word   native.Rect
}

type checkerCmdKind uint8

const (
	cmdFinished checkerCmdKind = iota
	cmdSkip
	cmdForget
	cmdLearn
	cmdLearnOpened
	cmdOpen
	cmdLocate
	cmdReplace
)

type checkerCmd struct {
	kind   checkerCmdKind
	id     uint64
	units  []uint16
	fix    *Fix
	opened Ticket
	line   native.Line
	text   string
}

type checkerCallbacks struct {
	isVisible       func() bool
	proofread       func(Check)
	showUnderlines  func(runID uint64, lines []native.Line)
	underlineOpened func(uint64, Target, *Fix)
	targetLocated   func(Ticket, bool)
	clickedOutside  func(*native.Line)
}

type Checker struct {
	started uint64
	clickID uint64
	running *checkerWorkerHandle
}

type checkerWorkerHandle struct {
	cmds  chan checkerCmd
	stop  chan struct{}
	waker *native.AXWaker
	done  chan struct{}
}

func (h *checkerWorkerHandle) send(cmd checkerCmd) bool {
	select {
	case h.cmds <- cmd:
		h.waker.Wake()
		return true
	default:
		return false
	}
}

func (h *checkerWorkerHandle) signalStop() {
	close(h.stop)
	h.waker.Wake()
}

func (c *Checker) Start(cb checkerCallbacks) {
	if c.running != nil {
		return
	}
	c.started++
	runID := c.started

	cmds := make(chan checkerCmd, 128)
	stop := make(chan struct{})
	ready := make(chan *native.AXWaker, 1)
	done := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		waker := native.NewAXWaker()
		ready <- waker
		if waker == nil {
			return
		}
		defer waker.Close()

		w := newCheckerWorker(runID, cmds, stop, cb)
		defer w.close()
		w.run()
	}()

	waker := <-ready
	if waker == nil {
		return
	}
	c.running = &checkerWorkerHandle{cmds: cmds, stop: stop, waker: waker, done: done}
	native.StartClickMonitor(cb.clickedOutside)
}

func (c *Checker) Stop() {
	c.clickID++
	if c.running != nil {
		c.running.signalStop()
		c.running = nil
	}
	native.StopClickMonitor()
	native.HideUnderlines()
}

func (c *Checker) Quit() {
	h := c.running
	c.Stop()
	if h != nil {
		select {
		case <-h.done:
		case <-time.After(checkerQuitWait):
		}
	}
}

func (c *Checker) Show(id uint64, lines []native.Line) {
	if c.running != nil && id == c.started {
		native.ShowUnderlines(lines)
	}
}

func (c *Checker) Clicked(line *native.Line) {
	// A second click may arrive before the worker returns the first correction.
	c.clickID++
	if c.running != nil && line != nil {
		c.running.send(checkerCmd{kind: cmdOpen, id: c.clickID, line: *line})
	}
}

func (c *Checker) Finished(id uint64, units []uint16, fix *Fix) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdFinished, id: id, units: units, fix: fix})
	}
}

func (c *Checker) Skip(id uint64) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdSkip, id: id})
	}
}

func (c *Checker) Forget() {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdForget})
	}
}

func (c *Checker) Learn(target Target, fix Fix) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdLearnOpened, opened: target.Opened, fix: &fix})
	}
}

func (c *Checker) LearnFine(paragraph string) {
	if c.running == nil {
		return
	}
	units := utf16.Encode([]rune(paragraph))
	f := Fix{Text: paragraph, Changes: diff.Words(paragraph, paragraph)}
	c.running.send(checkerCmd{kind: cmdLearn, units: units, fix: &f})
}

func (c *Checker) Locate(target Target) bool {
	if c.running == nil {
		return false
	}
	return c.running.send(checkerCmd{kind: cmdLocate, opened: target.Opened})
}

func (c *Checker) Replace(text string) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdReplace, text: text})
	}
}
