package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Where the pointer clicks, in stage DIPs, measured from stills of the
// panel (go run ./scripts/demo -stills …).
const (
	p1X, p1Y = 379.0, 212.0 // the panel under "in friday"

	wordX, wordY           = 659.0, 196.0 // "in friday" in Mail
	replace1X, replace1Y   = 864.0, 537.0
	translateX, translateY = 685.0, 207.0
	dmRowX, dmRowY         = 445.0, 325.0
	composerX, composerY   = 760.0, 500.0
	micX, micY             = 985.0, 142.0
	stopX, stopY           = 1009.0, 151.0
	fix3X, fix3Y           = 588.0, 207.0
	replace3X, replace3Y   = 974.0, 334.0
)

// move takes the pointer to x, y, arriving at at; a click follows it.
type move struct {
	at, x, y float64
	click    bool
}

var moves = []move{
	{0, 930, 470, false},
	{T.panel1 - 0.15, wordX, wordY, true},
	{T.replace1 - 0.1, replace1X, replace1Y, true},
	{T.translate - 0.1, translateX, translateY, true},
	{T.openDM - 0.1, dmRowX, dmRowY, true},
	{T.summon3 - 0.55, composerX, composerY, true},
	{T.listen - 0.1, micX, micY, true},
	{T.stop - 0.1, stopX, stopY, true},
	{T.fix3 - 0.1, fix3X, fix3Y, true},
	{T.replace3 - 0.1, replace3X, replace3Y, true},
	{T.end - 0.6, 930, 470, false},
}

// travel is how long a move takes, by its distance.
func travel(dx, dy float64) float64 {
	return 0.35 + math.Min(0.4, math.Hypot(dx, dy)/1400)
}

func pointerAt(t float64) (x, y, press float64) {
	x, y = moves[0].x, moves[0].y
	for i := 1; i < len(moves); i++ {
		m, from := moves[i], moves[i-1]
		d := travel(m.x-from.x, m.y-from.y)
		if t < m.at-d {
			break
		}
		p := inOutCubic(prog(t, m.at-d, m.at))
		x, y = lerp(from.x, m.x, p), lerp(from.y, m.y, p)
		if m.click && t >= m.at {
			press = math.Max(press, 1-prog(t, m.at, m.at+0.4))
		}
	}
	return x, y, press
}

var arrow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><path d="M8.2 4.6v17.2l4-3.9 2.6 6.1 3-1.3-2.6-6h5.7z" fill="#000" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>`))

func (v *vid) pointer() {
	// A ring that spreads where it clicks.
	ui.Box().Style(s.Position(s.Absolute), s.Size(36), s.Radius(18), s.BorderWidth(2), v.dyn(func(t float64) s.Attr {
		x, y, press := pointerAt(t)
		grow := 1 - press
		return s.Of(s.Left(f32(x-18)), s.Top(f32(y-18)), s.BorderColor(v.th.accent.Alpha(f32(0.7*press))),
			s.Background(v.th.accent.Alpha(f32(0.14*press))), s.Pose(s.Transform{Scale: f32(0.3 + 0.9*grow)}))
	}))
	ui.Icon(arrow).Style(s.Position(s.Absolute), s.Size(28), v.dyn(func(t float64) s.Attr {
		x, y, press := pointerAt(t)
		squeeze := 1 - 0.12*math.Sin(math.Min(1, (1-press)*3)*math.Pi)*on(press > 0)
		return s.Of(s.Left(f32(x-8.2)), s.Top(f32(y-4.6)),
			s.Pose(s.Transform{Scale: f32(squeeze), OriginX: s.Frac(0.29), OriginY: s.Frac(0.16)}))
	}))
}
