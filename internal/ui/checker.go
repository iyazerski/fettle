package ui

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/document"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/rich"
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
	cmdStop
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

func (c *Checker) Start(cb checkerCallbacks) {
	if c.running != nil {
		return
	}
	c.started++
	runID := c.started

	cmds := make(chan checkerCmd, 128)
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

		w := newCheckerWorker(runID, cmds, cb)
		defer w.close()
		w.run()
	}()

	waker := <-ready
	if waker == nil {
		return
	}
	c.running = &checkerWorkerHandle{cmds: cmds, waker: waker, done: done}
	native.StartClickMonitor(cb.clickedOutside)
}

func (c *Checker) Stop() {
	if c.running != nil {
		c.running.send(checkerCmd{kind: cmdStop})
		c.running = nil
	}
	native.StopClickMonitor()
	native.HideUnderlines()
}

func (c *Checker) Quit() {
	if c.running != nil {
		h := c.running
		c.running = nil
		h.send(checkerCmd{kind: cmdStop})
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

// --- Checker Worker (runs on its own locked OS thread) ---

type wordRect struct {
	word diff.Range
	rect *native.Rect
}

type fieldLayout struct {
	frame   *native.Rect
	visible *diff.Range
	words   []wordRect
	runs    *native.AXRuns
}

func (l *fieldLayout) reset() {
	if l.runs != nil {
		l.runs.Close()
		l.runs = nil
	}
	l.frame = nil
	l.visible = nil
	l.words = nil
}

type checkerSession struct {
	field   *native.AXField
	doc     *document.Document
	edited  time.Time
	layout  fieldLayout
	reqID   uint64
	reqStop context.CancelFunc
}

func (s *checkerSession) close() {
	if s.reqStop != nil {
		s.reqStop()
		s.reqStop = nil
	}
	s.layout.reset()
	if s.field != nil {
		s.field.Close()
		s.field = nil
	}
}

type openedParagraph struct {
	opened Ticket
	field  *native.AXField
	r      diff.Range
	units  []uint16
}

func (p *openedParagraph) close() {
	if p != nil && p.field != nil {
		p.field.Close()
		p.field = nil
	}
}

func (p *openedParagraph) holds() bool {
	units, ok := p.field.ReadUTF16(checkerMaxText)
	if !ok || p.r.End > len(units) {
		return false
	}
	return slices.Equal(units[p.r.Start:p.r.End], p.units)
}

func (p *openedParagraph) selectRange() bool {
	return p.holds() && p.field.Select(p.r.Start, p.r.End)
}

type checkerWorker struct {
	id        uint64
	cmds      chan checkerCmd
	cb        checkerCallbacks
	apps      *native.AXApps
	checks    uint64
	fixes     map[string]Fix
	watchPID  int32
	watch     *native.AXWatch
	session   *checkerSession
	recent    []*checkerSession
	leftAlone *native.AXField
	drawn     []native.Line
	opened    *openedParagraph
	nextTick  time.Time
	idleAt    time.Time
	mu        sync.Mutex
}

func newCheckerWorker(id uint64, cmds chan checkerCmd, cb checkerCallbacks) *checkerWorker {
	return &checkerWorker{
		id:       id,
		cmds:     cmds,
		cb:       cb,
		apps:     native.NewAXApps(),
		fixes:    make(map[string]Fix),
		nextTick: time.Now(),
	}
}

func (w *checkerWorker) close() {
	if w.session != nil {
		w.session.close()
	}
	for _, s := range w.recent {
		s.close()
	}
	w.recent = nil
	if w.leftAlone != nil {
		w.leftAlone.Close()
	}
	if w.opened != nil {
		w.opened.close()
	}
	if w.watch != nil {
		w.watch.Close()
	}
	if w.apps != nil {
		w.apps.Close()
	}
}

func utf16Key(u []uint16) string {
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return string(b)
}

func (w *checkerWorker) run() {
	for {
		due := w.nextTick
		if !w.idleAt.IsZero() && w.idleAt.Before(due) {
			due = w.idleAt
		}
		wait := time.Until(due)
		if wait < 0 {
			wait = 0
		}
		native.AXWait(wait)

		for {
			select {
			case cmd := <-w.cmds:
				if cmd.kind == cmdStop {
					return
				}
				w.take(cmd)
			default:
				goto afterCmds
			}
		}
	afterCmds:
		now := time.Now()
		idle := !w.idleAt.IsZero() && !w.idleAt.After(now)
		changed := w.watch != nil && w.watch.TakeChanged()
		if changed || idle || !w.nextTick.After(now) {
			if idle {
				w.idleAt = time.Time{}
			}
			w.nextTick = now.Add(checkerTick)
			w.refresh()
		}
	}
}

func (w *checkerWorker) checking(id uint64) *checkerSession {
	if w.session != nil {
		if cid, ok := w.session.doc.Checking(); ok && cid == id {
			return w.session
		}
	}
	for _, s := range w.recent {
		if cid, ok := s.doc.Checking(); ok && cid == id {
			return s
		}
	}
	return nil
}

func (w *checkerWorker) take(cmd checkerCmd) {
	switch cmd.kind {
	case cmdAsking:
		if s := w.checking(cmd.id); s != nil {
			s.reqID = cmd.id
			s.reqStop = cmd.cancel
		}
	case cmdFinished:
		w.finished(cmd.id, cmd.units, cmd.fix)
	case cmdSkip:
		if s := w.checking(cmd.id); s != nil {
			s.reqStop = nil
			s.doc.Skip()
		}
	case cmdForget:
		clear(w.fixes)
		if w.session != nil {
			w.session.close()
			w.session = nil
		}
		for _, s := range w.recent {
			s.close()
		}
		w.recent = nil
	case cmdLearn:
		if cmd.fix != nil {
			w.remember(cmd.units, *cmd.fix)
		}
	case cmdLearnOpened:
		if w.opened != nil && w.opened.opened == cmd.opened && cmd.fix != nil {
			w.remember(w.opened.units, *cmd.fix)
		}
	case cmdOpen:
		w.open(cmd.line)
	case cmdLocate:
		found := w.opened != nil && w.opened.opened == cmd.opened && w.opened.holds()
		w.cb.targetLocated(cmd.opened, found)
	case cmdReplace:
		if w.opened != nil && w.opened.selectRange() {
			time.Sleep(pasteDelay)
			old := string(utf16.Decode(w.opened.units))
			var clip rich.Clip
			if copied, ok := native.CopySelection(); ok {
				clip = rich.Replacement(copied.Clip, old, cmd.text, native.EditRTF)
			} else {
				clip = rich.PlainClip(cmd.text)
			}
			native.Paste(clip)
		} else {
			fmt.Fprintln(os.Stderr, "pasting a fix: the paragraph moved")
		}
	}
}

func (w *checkerWorker) pause() {
	w.park()
	w.show(nil)
}

func (w *checkerWorker) park() {
	if w.session == nil {
		return
	}
	if len(w.recent) == checkerRecent {
		w.recent[0].close()
		w.recent = w.recent[1:]
	}
	w.recent = append(w.recent, w.session)
	w.session = nil
}

func (w *checkerWorker) refresh() {
	if w.cb.isVisible() {
		w.pause()
		return
	}
	focus, ok := w.apps.Focused()
	if !ok {
		w.pause()
		return
	}
	if w.watch == nil || w.watchPID != focus.PID {
		if w.watch != nil {
			w.watch.Close()
		}
		w.watch = native.NewAXWatch(focus.PID)
		w.watchPID = focus.PID
	}

	same := w.session != nil && w.session.field.Equal(focus.Field)
	if !same && !w.underlinesIn(focus.Field) {
		focus.Field.Close()
		w.pause()
		return
	}
	units, ok := focus.Field.ReadUTF16(checkerMaxText)
	if !ok {
		focus.Field.Close()
		w.pause()
		return
	}

	if same {
		focus.Field.Close()
		if start, edited := w.session.doc.Edit(units); edited {
			now := time.Now()
			w.session.edited = now
			kept := w.session.layout.words[:0]
			for _, wr := range w.session.layout.words {
				if wr.word.End <= start {
					kept = append(kept, wr)
				}
			}
			w.session.layout.words = kept
			if w.session.layout.runs != nil {
				w.session.layout.runs.Close()
				w.session.layout.runs = nil
			}
			w.idleAt = now.Add(checkerIdle)
		}
	} else {
		var back *checkerSession
		for i, s := range w.recent {
			if s.field.Equal(focus.Field) {
				back = s
				w.recent = slices.Delete(w.recent, i, i+1)
				break
			}
		}
		w.park()
		if back != nil {
			focus.Field.Close()
			back.layout.reset()
			if _, edited := back.doc.Edit(units); edited {
				now := time.Now()
				back.edited = now
				w.idleAt = now.Add(checkerIdle)
			}
			w.session = back
		} else {
			doc := document.New(units, func(para []uint16) []document.Range {
				if f, ok := w.fixes[utf16Key(para)]; ok {
					return diff.Marks(f.Changes)
				}
				return nil
			})
			w.session = &checkerSession{
				field: focus.Field,
				doc:   doc,
			}
		}
	}

	w.request()
	w.draw()
}

func (w *checkerWorker) underlinesIn(field *native.AXField) bool {
	if w.leftAlone != nil && w.leftAlone.Equal(field) {
		return false
	}
	prose := field.IsTextArea() && !field.OnMessengerSite()
	if !prose {
		if w.leftAlone != nil {
			w.leftAlone.Close()
		}
		w.leftAlone = field.Clone()
	}
	return prose
}

func (w *checkerWorker) finished(id uint64, units []uint16, fix *Fix) {
	current := false
	if w.session != nil {
		if cid, ok := w.session.doc.Checking(); ok && cid == id {
			current = true
		}
	}
	s := w.checking(id)
	if s == nil {
		return
	}
	s.reqStop = nil
	var marks []diff.Range
	hasMarks := false
	if fix != nil {
		marks = diff.Marks(fix.Changes)
		hasMarks = true
		w.remember(units, *fix)
	}
	s.doc.Finish(id, marks, hasMarks)
	if current {
		w.request()
		w.draw()
	}
}

func (w *checkerWorker) remember(units []uint16, fix Fix) {
	if len(w.fixes) >= checkerMaxFixes {
		clear(w.fixes)
	}
	w.fixes[utf16Key(units)] = fix
}

func (w *checkerWorker) open(line native.Line) {
	if w.session == nil {
		return
	}
	text := w.session.doc.Text()
	r := document.Paragraph(text, line.At)
	units := slices.Clone(text[r.Start:r.End])

	opened := NewTicket()
	if w.opened != nil && w.opened.field.Equal(w.session.field) && w.opened.r == r && slices.Equal(w.opened.units, units) {
		opened = w.opened.opened
	} else {
		if w.opened != nil {
			w.opened.close()
		}
		w.opened = &openedParagraph{
			opened: opened,
			field:  w.session.field.Clone(),
			r:      r,
			units:  units,
		}
	}
	target := Target{
		Opened: opened,
		Text:   string(utf16.Decode(units)),
		Word:   line.Word,
	}
	var fixCopy *Fix
	if f, ok := w.fixes[utf16Key(units)]; ok {
		cp := Fix{Text: f.Text, Changes: slices.Clone(f.Changes)}
		fixCopy = &cp
	}
	w.cb.underlineOpened(target, fixCopy)
}

func (w *checkerWorker) request() {
	if w.session == nil {
		return
	}
	if !w.session.edited.IsZero() && time.Since(w.session.edited) < checkerIdle {
		return
	}
	for {
		req, ok := w.session.doc.Next(w.checks + 1)
		if !ok {
			return
		}
		w.checks = req.ID
		if len(req.Text) > checkerMaxPara {
			w.session.doc.Finish(req.ID, nil, false)
			continue
		}
		if f, ok := w.fixes[utf16Key(req.Text)]; ok {
			w.session.doc.Finish(req.ID, diff.Marks(f.Changes), true)
			continue
		}
		w.cb.proofread(Check{
			ID:    req.ID,
			Units: req.Text,
			Text:  string(utf16.Decode(req.Text)),
		})
		return
	}
}

func (w *checkerWorker) draw() {
	if w.session == nil {
		return
	}
	field := w.session.field
	var frame *native.Rect
	if fr, ok := field.Frame(); ok {
		frame = &fr
	}
	var visible *diff.Range
	if vs, ve, ok := field.Visible(); ok {
		r := diff.Range{Start: vs, End: ve}
		visible = &r
	}
	layout := &w.session.layout
	if !sameRectPtr(layout.frame, frame) || !sameRangePtr(layout.visible, visible) {
		layout.reset()
		layout.frame = frame
		layout.visible = visible
	}

	typing := !w.session.edited.IsZero() && time.Since(w.session.edited) < checkerIdle
	caret := -1
	if typing {
		if s, e, ok := field.Selection(); ok && s == e {
			caret = s
		}
	}

	text := w.session.doc.Text()
	mistakes := w.session.doc.Mistakes()
	from, to := 0, len(mistakes)
	if layout.visible != nil {
		from = partitionPoint(len(mistakes), func(i int) bool { return mistakes[i].End <= layout.visible.Start })
		to = partitionPoint(len(mistakes), func(i int) bool { return mistakes[i].Start < layout.visible.End })
		if to < from {
			to = from
		}
	}

	var lines []native.Line
	var asked []wordRect
	lookups := 0
outer:
	for _, mr := range mistakes[from:to] {
		if caret >= 0 && mr.Start <= caret && caret <= mr.End {
			continue
		}
		for _, wr := range splitUTF16Words(text, mr) {
			if len(lines) == checkerMaxLines {
				break outer
			}
			var rect *native.Rect
			found := false
			for _, known := range layout.words {
				if known.word == wr {
					rect = known.rect
					found = true
					break
				}
			}
			if !found {
				if lookups == checkerMaxLookups {
					break outer
				}
				lookups++
				if r, ok := field.Bounds(wr.Start, wr.End); ok {
					if insideFrame(r, frame) {
						cp := r
						rect = &cp
					}
				} else {
					if layout.runs == nil {
						layout.runs = field.Runs(text)
					}
					if r, ok := layout.runs.Bounds(wr.Start, wr.End); ok && insideFrame(r, frame) {
						cp := r
						rect = &cp
					}
				}
			}
			asked = append(asked, wordRect{word: wr, rect: rect})
			if rect != nil {
				lines = append(lines, native.Line{Word: *rect, At: mr.Start})
			}
		}
	}
	layout.words = asked
	w.show(lines)
}

func (w *checkerWorker) show(lines []native.Line) {
	if slices.Equal(lines, w.drawn) {
		return
	}
	w.drawn = slices.Clone(lines)
	w.cb.showUnderlines(w.id, lines)
}

func insideFrame(r native.Rect, frame *native.Rect) bool {
	if frame == nil {
		return true
	}
	return frame.Contains(r.X+r.W/2, r.Y+r.H/2)
}

func sameRectPtr(a, b *native.Rect) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameRangePtr(a, b *diff.Range) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func partitionPoint(n int, pred func(int) bool) int {
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi) / 2
		if pred(mid) {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

func splitUTF16Words(text []uint16, r diff.Range) []diff.Range {
	end := min(r.End, len(text))
	i := r.Start
	var out []diff.Range
	for i < end {
		for i < end && unicode.IsSpace(rune(text[i])) {
			i++
		}
		start := i
		for i < end && !unicode.IsSpace(rune(text[i])) {
			i++
		}
		if start < i {
			out = append(out, diff.Range{Start: start, End: i})
		}
	}
	return out
}
