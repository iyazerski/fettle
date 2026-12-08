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
	ID    uint64
	Units []uint16
	Text  string
}

type Target struct {
	Opened Ticket
	Text   string
	Word   native.Rect
}

type checkerCmdKind uint8

const (
	cmdAsking checkerCmdKind = iota
	cmdFinished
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
	cancel context.CancelFunc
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
	underlineOpened func(Target, *Fix)
	targetLocated   func(Ticket, bool)
	clickedOutside  func(x, y float64)
}

type Checker struct {
	started uint64
	running *checkerWorkerHandle
}

type checkerWorkerHandle struct {
	cmds  chan checkerCmd
	stop  chan struct{}
	waker *native.AXWaker
	done  chan struct{}
}

func (h *checkerWorkerHandle) send(cmd checkerCmd) {
	select {
	case h.cmds <- cmd:
		if h.waker != nil {
			h.waker.Wake()
		}
	default:
	}
}

func (h *checkerWorkerHandle) signalStop() {
	close(h.stop)
	if h.waker != nil {
		h.waker.Wake()
	}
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
	if c.running != nil {
		c.running.signalStop()
		c.running = nil
	}
	native.StopClickMonitor()
	native.HideUnderlines()
}

func (c *Checker) Quit() {
	if c.running != nil {
		h := c.running
		c.running = nil
		h.signalStop()
		select {
		case <-h.done:
		case <-time.After(checkerQuitWait):
		}
	}
	native.StopClickMonitor()
	native.HideUnderlines()
}

func (c *Checker) Show(id uint64, lines []native.Line) {
	if c.running != nil && id == c.started {
		native.ShowUnderlines(lines)
	}
}

func (c *Checker) Clicked(x, y float64) {
	if c.running == nil {
		return
	}
	if line, ok := native.HitUnderline(x, y); ok {
		c.running.send(checkerCmd{kind: cmdOpen, line: line})
	}
}

func (c *Checker) Asking(id uint64, cancel context.CancelFunc) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdAsking, id: id, cancel: cancel})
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
	c.running.send(checkerCmd{kind: cmdLocate, opened: target.Opened})
	return true
}

func (c *Checker) Replace(text string) {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdReplace, text: text})
	}
}
