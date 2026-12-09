package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The phone cut puts the caption above the scene and moves a camera over
// the desktop stage, so the panel fills the width while it's open.
const (
	mobileW, mobileH = 580, 640 // DIPs, drawn at 2x
	captionH         = 170
	viewW, viewH     = mobileW, mobileH - captionH
)

func (v *vid) stageMobile() {
	th := v.th
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(th.bg)).Children(func() {
		for i, c := range captions {
			ui.Column().Style(abs(28, 0), s.Width(mobileW-56), s.Height(captionH), s.Justify(s.Center), v.captionMotion(i)).Children(func() {
				v.progress(i, s.MarginBottom(16))
				ui.Text(c.title1+" "+c.title2).Style(s.FontSize(30), s.FontWeight(s.Weight(750)), s.LetterSpacing(-0.8), s.LineHeight(1.1), s.TextColor(th.text))
				ui.Text(c.body).Style(s.MarginTop(10), s.FontSize(16), s.LineHeight(1.45), s.TextColor(th.muted))
			})
		}
		ui.Box().Style(abs(0, captionH), s.Size(viewW, viewH), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(abs(0, 0), s.Size(stageW, stageH), v.dyn(func(t float64) s.Attr {
				scale, cx, cy := camera(t)
				return s.Pose(s.Transform{X: f32(viewW/2 - cx*scale), Y: f32(viewH/2 - cy*scale), Scale: f32(scale), OriginX: s.Frac(0), OriginY: s.Frac(0)})
			})).Children(func() {
				v.mail()
				v.chat()
				v.fettle()
				v.speech()
				v.pointer()
			})
		})
		v.keys(28, mobileH-28-46)
	})
}

// camera is the zoom and the stage point at the view's center. It shows
// the whole window, and moves in on the panel while the panel is open.
func camera(t float64) (scale, cx, cy float64) {
	wide := (viewW - 24) / winW
	wx, wy := winMidX, winY+winH/2

	zoom, scene := 0.0, 0
	for i, sp := range panelSpans {
		z := min(inOutCubic(prog(t, sp[0]-0.1, sp[0]+0.5)), 1-inOutCubic(prog(t, sp[1]+0.1, sp[1]+0.7)))
		if z > zoom {
			zoom, scene = z, i
		}
	}
	px, py := panelAt(scene)
	// The panel's top sits just below the view's top edge.
	zx, zy := px+panelW/2, py-28+viewH/2
	return lerp(wide, 1, zoom), lerp(wx, zx, zoom), lerp(wy, zy, zoom)
}
