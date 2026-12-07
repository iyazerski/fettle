//go:build darwin

package native

import (
	"encoding/binary"
	"sync"
	"time"
)

// --- Accessibility: Apps, Field, Runs, Watch, Waker ---

type AXApps struct {
	ptr uintptr
}

func NewAXApps() *AXApps {
	if err := Init(); err != nil {
		return nil
	}
	return &AXApps{ptr: fnAXAppsNew()}
}

func (a *AXApps) Close() {
	if a != nil && a.ptr != 0 {
		fnAXAppsFree(a.ptr)
		a.ptr = 0
	}
}

type AXFocus struct {
	PID   int32
	Field *AXField
}

func (a *AXApps) Focused() (AXFocus, bool) {
	if a == nil || a.ptr == 0 {
		return AXFocus{}, false
	}
	var pid int32
	fp := fnAXAppsFocused(a.ptr, &pid)
	if fp == 0 {
		return AXFocus{}, false
	}
	return AXFocus{PID: pid, Field: &AXField{ptr: fp}}, true
}

type AXField struct {
	ptr uintptr
}

func (f *AXField) Clone() *AXField {
	if f == nil || f.ptr == 0 {
		return nil
	}
	return &AXField{ptr: fnAXFieldRetain(f.ptr)}
}

func (f *AXField) Close() {
	if f != nil && f.ptr != 0 {
		fnAXFieldRelease(f.ptr)
		f.ptr = 0
	}
}

func (f *AXField) Equal(other *AXField) bool {
	if f == nil || other == nil || f.ptr == 0 || other.ptr == 0 {
		return false
	}
	return fnAXFieldEqual(f.ptr, other.ptr) != 0
}

func (f *AXField) IsTextArea() bool {
	return f != nil && f.ptr != 0 && fnAXFieldIsTextArea(f.ptr) != 0
}

func (f *AXField) OnMessengerSite() bool {
	return f != nil && f.ptr != 0 && fnAXFieldOnMessengerSite(f.ptr) != 0
}

func (f *AXField) ReadUTF16(maxUnits int) ([]uint16, bool) {
	if f == nil || f.ptr == 0 {
		return nil, false
	}
	var byteLen int
	var ok int32
	raw := copyAndFreeBytes(fnAXFieldReadUTF16(f.ptr, maxUnits, &byteLen, &ok), byteLen)
	if ok == 0 {
		return nil, false
	}
	n := len(raw) / 2
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return units, true
}

func (f *AXField) Selection() (int, int, bool) {
	if f == nil || f.ptr == 0 {
		return 0, 0, false
	}
	var s, e int
	if fnAXFieldSelection(f.ptr, &s, &e) == 0 {
		return 0, 0, false
	}
	return s, e, true
}

func (f *AXField) Visible() (int, int, bool) {
	if f == nil || f.ptr == 0 {
		return 0, 0, false
	}
	var s, e int
	if fnAXFieldVisible(f.ptr, &s, &e) == 0 {
		return 0, 0, false
	}
	return s, e, true
}

func (f *AXField) Frame() (Rect, bool) {
	if f == nil || f.ptr == 0 {
		return Rect{}, false
	}
	var r Rect
	if fnAXFieldFrame(f.ptr, &r.X, &r.Y, &r.W, &r.H) == 0 {
		return Rect{}, false
	}
	return r, true
}

func (f *AXField) Bounds(start, end int) (Rect, bool) {
	if f == nil || f.ptr == 0 || end < start {
		return Rect{}, false
	}
	var r Rect
	if fnAXFieldBounds(f.ptr, start, end-start, &r.X, &r.Y, &r.W, &r.H) == 0 {
		return Rect{}, false
	}
	return r, true
}

func (f *AXField) Select(start, end int) bool {
	if f == nil || f.ptr == 0 || end < start {
		return false
	}
	return fnAXFieldSelect(f.ptr, start, end-start) != 0
}

func (f *AXField) Runs(units []uint16) *AXRuns {
	if f == nil || f.ptr == 0 {
		return nil
	}
	var p *uint16
	if len(units) > 0 {
		p = &units[0]
	}
	return &AXRuns{ptr: fnAXRunsNew(f.ptr, p, len(units))}
}

type AXRuns struct {
	ptr uintptr
}

func (r *AXRuns) Bounds(start, end int) (Rect, bool) {
	if r == nil || r.ptr == 0 || end < start {
		return Rect{}, false
	}
	var rect Rect
	if fnAXRunsBounds(r.ptr, start, end, &rect.X, &rect.Y, &rect.W, &rect.H) == 0 {
		return Rect{}, false
	}
	return rect, true
}

func (r *AXRuns) Close() {
	if r != nil && r.ptr != 0 {
		fnAXRunsFree(r.ptr)
		r.ptr = 0
	}
}

type AXWatch struct {
	ptr uintptr
}

func NewAXWatch(pid int32) *AXWatch {
	if err := Init(); err != nil {
		return nil
	}
	p := fnAXWatchNew(pid)
	if p == 0 {
		return nil
	}
	return &AXWatch{ptr: p}
}

func (w *AXWatch) TakeChanged() bool {
	return w != nil && w.ptr != 0 && fnAXWatchTakeChanged(w.ptr) != 0
}

func (w *AXWatch) Close() {
	if w != nil && w.ptr != 0 {
		fnAXWatchFree(w.ptr)
		w.ptr = 0
	}
}

type AXWaker struct {
	ptr uintptr
}

func NewAXWaker() *AXWaker {
	if err := Init(); err != nil {
		return nil
	}
	p := fnAXWakerNew()
	if p == 0 {
		return nil
	}
	return &AXWaker{ptr: p}
}

func (w *AXWaker) Wake() {
	if w != nil && w.ptr != 0 {
		fnAXWakerWake(w.ptr)
	}
}

func (w *AXWaker) Close() {
	if w != nil && w.ptr != 0 {
		fnAXWakerFree(w.ptr)
		w.ptr = 0
	}
}

func AXWait(d time.Duration) {
	if err := Init(); err != nil {
		time.Sleep(d)
		return
	}
	fnAXWait(d.Seconds())
}

// --- Underlines & Global Click Monitor ---

var (
	clicksMu      sync.Mutex
	clicksHandler func(x, y float64)
)

func ShowUnderlines(lines []Line) {
	if err := Init(); err != nil {
		return
	}
	if len(lines) == 0 {
		fnUnderlinesHide()
		return
	}
	rects := make([]float64, len(lines)*4)
	ats := make([]int64, len(lines))
	for i, l := range lines {
		base := i * 4
		rects[base] = l.Word.X
		rects[base+1] = l.Word.Y
		rects[base+2] = l.Word.W
		rects[base+3] = l.Word.H
		ats[i] = int64(l.At)
	}
	fnUnderlinesShow(&rects[0], &ats[0], len(lines))
}

func HideUnderlines() {
	if err := Init(); err != nil {
		return
	}
	fnUnderlinesHide()
}

func HitUnderline(x, y float64) (Line, bool) {
	if err := Init(); err != nil {
		return Line{}, false
	}
	var r Rect
	var at int64
	if fnUnderlinesHit(x, y, &r.X, &r.Y, &r.W, &r.H, &at) == 0 {
		return Line{}, false
	}
	return Line{Word: r, At: int(at)}, true
}

func StartClickMonitor(onClick func(x, y float64)) {
	if err := Init(); err != nil {
		return
	}
	clicksMu.Lock()
	clicksHandler = onClick
	clicksMu.Unlock()
	fnClicksStart(cbClicks)
}

func StopClickMonitor() {
	if err := Init(); err != nil {
		return
	}
	clicksMu.Lock()
	clicksHandler = nil
	clicksMu.Unlock()
	fnClicksStop()
}

// --- Dictation ---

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

var (
	dictMu       sync.Mutex
	dictAuthReqs = map[uint64]func(DictationProblem){}
	dictActive   *DictationHandler
	dictActiveID uint64
)

func AuthorizeDictation(done func(DictationProblem)) {
	if err := Init(); err != nil {
		done(DictationUnavailable)
		return
	}
	id := nextReqID.Add(1)
	dictMu.Lock()
	dictAuthReqs[id] = done
	dictMu.Unlock()
	fnDictationAuthorize(id, cbDictAuth)
}

func StartDictation(h *DictationHandler) DictationProblem {
	if err := Init(); err != nil {
		return DictationUnavailable
	}
	id := nextReqID.Add(1)
	dictMu.Lock()
	dictActive = h
	dictActiveID = id
	dictMu.Unlock()
	rc := DictationProblem(fnDictationStart(id, cbDictWords, cbDictLevel, cbDictError))
	if rc != DictationOK {
		dictMu.Lock()
		if dictActiveID == id {
			dictActive = nil
		}
		dictMu.Unlock()
	}
	return rc
}

func StopDictation() {
	if err := Init(); err != nil {
		return
	}
	fnDictationStop()
}

func CancelDictation() {
	if err := Init(); err != nil {
		return
	}
	dictMu.Lock()
	dictActive = nil
	dictMu.Unlock()
	fnDictationCancel()
}
