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
	ptr := fnAXFieldReadUTF16(f.ptr, maxUnits, &byteLen, &ok)
	raw := copyAndFreeBytes(ptr, byteLen)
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
	mu  sync.Mutex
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
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.ptr != 0 {
		fnAXWakerWake(w.ptr)
	}
	w.mu.Unlock()
}

func (w *AXWaker) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.ptr != 0 {
		fnAXWakerFree(w.ptr)
		w.ptr = 0
	}
	w.mu.Unlock()
}

func AXWait(d time.Duration) {
	if err := Init(); err != nil {
		time.Sleep(d)
		return
	}
	fnAXWait(d.Seconds())
}
