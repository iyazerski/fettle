package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	answerMaxH    = 300
	languagesMaxH = 240
)

var (
	fettleDarkTheme  = makeFettleTheme(true)
	fettleLightTheme = makeFettleTheme(false)
)

func border(w float32, c s.Color) s.Attr {
	return s.Of(s.BorderWidth(w), s.BorderColor(c))
}

func makeFettleTheme(dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Accent = s.Hex("#8b5cf6")
		t.AccentHover = s.Hex("#9b72f8")
		t.AccentPressed = s.Hex("#7c3aed")
		t.AccentText = s.Hex("#ffffff")
		t.Background = s.Hex("#1e1e23")
		t.Surface = s.Hex("#27272e")
		t.SurfaceHover = s.Hex("#32323b")
		t.SurfacePressed = s.Hex("#3c3c47")
	} else {
		t = ui.LightTheme()
		t.Accent = s.Hex("#7c3aed")
		t.AccentHover = s.Hex("#6d28d9")
		t.AccentPressed = s.Hex("#5b21b6")
		t.AccentText = s.Hex("#ffffff")
		t.Background = s.Hex("#ffffff")
		t.Surface = s.Hex("#f4f4f6")
		t.SurfaceHover = s.Hex("#e8e8ec")
		t.SurfacePressed = s.Hex("#dcdce2")
	}
	return t
}

func (st *State) activeTheme() *ui.Theme {
	if st.IsDark() {
		return fettleDarkTheme
	}
	return fettleLightTheme
}

func iconBtn(ic *ui.SVG, tip string, active bool, onClick func()) ui.Element {
	btn := ui.Button("").
		Label(tip).
		Style(
			s.Width(26),
			s.Height(26),
			s.Padding(0),
			s.Radius(7),
			s.Background(s.Transparent),
			border(0, s.Transparent),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).
		OnClick(onClick).
		Children(func() {
			ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		})
	if active {
		btn.Style(s.Background(s.RGBA(139, 92, 246, 0.18)))
	}
	return btn
}

func scrollBox(content func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxHeight(answerMaxH),
		s.Overflow(s.Scroll),
	).Children(content)
}

func noteView(msg string, failure bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
		col := s.Palette.TextMuted
		if failure {
			col = s.Hex("#ef4444")
			ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(col))
		}
		ui.Text(msg).Style(s.FontSize(12), s.TextColor(col), s.Grow(1))
	})
}

func dividerView() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
}
