//go:build darwin

package native

import (
	"sync"
)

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
