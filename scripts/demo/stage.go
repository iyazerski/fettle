package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type theme struct {
	dark                                  bool
	bg, text, muted, faint, line          s.Color
	win, winBar, winEdge                  s.Color
	side, sideSel, sideSelText            s.Color
	field, fieldEdge                      s.Color
	panelBg, panelEdge                    s.Color
	selection, caret, underline, added    s.Color
	keyBg, keyEdge, keyText, accent, link s.Color
	winShadow, panelShadow                s.BoxShadow
}

func themeFor(dark bool) theme {
	if dark {
		return theme{
			dark: true,
			bg:   s.Hex("#0f1115"), text: s.Hex("#eceef2"), muted: s.Hex("#98a0ae"), faint: s.Hex("#6b7280"), line: s.Hex("#2a2e38"),
			win: s.Hex("#1b1d23"), winBar: s.Hex("#22252c"), winEdge: s.RGBA(255, 255, 255, 0.09),
			side: s.Hex("#17191e"), sideSel: s.RGBA(139, 92, 246, 0.24), sideSelText: s.Hex("#f3f0ff"),
			field: s.Hex("#1f2229"), fieldEdge: s.Hex("#343844"),
			panelBg: s.Hex("#222228"), panelEdge: s.RGBA(255, 255, 255, 0.12),
			selection: s.RGBA(64, 120, 220, 0.55), caret: s.Hex("#eceef2"),
			underline: s.Hex("#ff453a"), added: s.RGBA(34, 197, 94, 0.28),
			keyBg: s.Hex("#262a33"), keyEdge: s.Hex("#3a3f4b"), keyText: s.Hex("#eceef2"),
			accent: s.Hex("#a78bfa"), link: s.Hex("#8b5cf6"),
			winShadow:   s.BoxShadow{Y: 18, Blur: 50, Color: s.RGBA(0, 0, 0, 0.55)},
			panelShadow: s.BoxShadow{Y: 16, Blur: 44, Color: s.RGBA(0, 0, 0, 0.6)},
		}
	}
	return theme{
		bg: s.Hex("#ffffff"), text: s.Hex("#14171d"), muted: s.Hex("#575f6d"), faint: s.Hex("#8a919e"), line: s.Hex("#e7e9ee"),
		win: s.Hex("#ffffff"), winBar: s.Hex("#f6f6f8"), winEdge: s.RGBA(0, 0, 0, 0.11),
		side: s.Hex("#f5f5f7"), sideSel: s.RGBA(124, 58, 237, 0.12), sideSelText: s.Hex("#4c1d95"),
		field: s.Hex("#ffffff"), fieldEdge: s.Hex("#d9dce3"),
		panelBg: s.Hex("#fbfbfc"), panelEdge: s.RGBA(0, 0, 0, 0),
		selection: s.RGBA(0, 99, 225, 0.22), caret: s.Hex("#14171d"),
		underline: s.Hex("#ff3b30"), added: s.RGBA(34, 197, 94, 0.22),
		keyBg: s.Hex("#ffffff"), keyEdge: s.Hex("#d4d7de"), keyText: s.Hex("#14171d"),
		accent: s.Hex("#7c3aed"), link: s.Hex("#7c3aed"),
		winShadow:   s.BoxShadow{Y: 18, Blur: 50, Color: s.RGBA(15, 23, 42, 0.13)},
		panelShadow: s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(15, 23, 42, 0.24)},
	}
}

// The host app's window, the same place in every scene.
const (
	winX, winY, winW, winH = 372.0, 40.0, 792.0, 520.0
	winMidX                = winX + winW/2
)

func (v *vid) stage() {
	if v.mobile {
		v.stageMobile()
		return
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(v.th.bg)).Children(func() {
		v.captions()
		v.mail()
		v.chat()
		v.fettle()
		v.speech()
		v.keys(56, 478)
		v.pointer()
	})
}

// window is a macOS window: traffic lights, a title bar, and body below it.
func (v *vid) window(opacity func(t float64) float64, bar func(), body func()) {
	th := v.th
	ui.Column().Style(
		abs(winX, winY), s.Size(s.Px(f32(winW)), s.Px(f32(winH))),
		s.Radius(12), s.Background(th.win), s.BorderWidth(1), s.BorderColor(th.winEdge),
		s.Shadow(th.winShadow), s.Overflow(s.Clip),
		v.dyn(func(t float64) s.Attr { return s.Opacity(f32(opacity(t))) }),
	).Children(func() {
		ui.Row().Style(s.Size(s.Fill, 40), s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
			s.Background(th.winBar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
			for _, c := range []string{"#ff5f57", "#febc2e", "#28c840"} {
				ui.Box().Style(s.Size(12), s.Radius(6), s.Background(s.Hex(c)))
			}
			ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.MarginRight(52)).Children(bar)
		})
		body()
	})
}

type caption struct {
	title1, title2, body, note string
}

var captions = []caption{
	{"Fix grammar", "in any app.", "Fettle underlines mistakes as you type. Click one to see the fix and replace it in place.", "Works in Mail, Slack, Notes, Chrome, and most Mac apps."},
	{"Translate", "in place.", "Select text, press ⌃⌥E, and get a natural translation in 40 languages.", "Keeps names, tone, and formatting."},
	{"Speak instead", "of type.", "Dictate, and Fettle drops ums, repeats, and false starts and adds punctuation.", "Uses Apple's speech recognition, on-device when supported."},
}

func (v *vid) sceneSpan(i int) [2]float64 {
	return [][2]float64{T.s1, T.s2, T.s3}[i]
}

// sceneAt is the scene on screen. The end of the video goes back to the
// first scene's start, so that it loops.
func sceneAt(t float64) int {
	switch {
	case t >= T.end-0.5:
		return 0
	case t >= T.s3[0]:
		return 2
	case t >= T.s2[0]:
		return 1
	}
	return 0
}

func (v *vid) captions() {
	th := v.th
	for i, c := range captions {
		ui.Column().Style(abs(56, 0), s.Width(276), s.Height(f32(stageH)), s.Justify(s.Center), v.captionMotion(i)).Children(func() {
			v.progress(i, s.MarginBottom(22))
			ui.Text(c.title1).Style(s.FontSize(34), s.FontWeight(s.Weight(750)), s.LetterSpacing(-1), s.LineHeight(1.08), s.TextColor(th.text))
			ui.Text(c.title2).Style(s.FontSize(34), s.FontWeight(s.Weight(750)), s.LetterSpacing(-1), s.LineHeight(1.08), s.TextColor(th.text))
			ui.Text(c.body).Style(s.MarginTop(16), s.FontSize(15), s.LineHeight(1.5), s.TextColor(th.muted))
			ui.Box().Style(s.Size(s.Fill, 1), s.Background(th.line), s.MarginTop(20), s.MarginBottom(12))
			ui.Text(c.note).Style(s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(th.faint))
		})
	}
}

// captionMotion fades caption i in and out with its scene. One caption
// leaves before the next comes in.
func (v *vid) captionMotion(i int) s.Attr {
	span := v.sceneSpan(i)
	return v.dyn(func(t float64) s.Attr {
		in := outCubic(prog(t, span[0]+0.05, span[0]+0.45))
		if i == 0 {
			in = 1
			if t >= T.end-0.5 {
				in = outCubic(prog(t, T.end-0.3, T.end))
			}
		}
		out := prog(t, span[1]-0.35, span[1]-0.05)
		if i == 0 && t >= T.end-0.5 {
			out = 0
		}
		o := math.Min(in, 1-out)
		y := 10*(1-in) - 8*out
		return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(y)}))
	})
}

// progress is a bar per scene, filling as caption i's scene plays.
func (v *vid) progress(i int, attrs ...s.Attr) {
	th := v.th
	span := v.sceneSpan(i)
	ui.Row().Style(append([]s.Attr{s.Gap(6)}, attrs...)...).Children(func() {
		for j := range captions {
			ui.Box().Style(s.Size(30, 3), s.Radius(2), s.Background(th.line), s.Overflow(s.Clip)).Children(func() {
				ui.Box().Style(s.Height(s.Fill), s.Background(th.accent), v.dyn(func(t float64) s.Attr {
					p := 0.0
					if j < i {
						p = 1
					} else if j == i && !(i == 0 && t >= T.end-0.5) {
						p = prog(t, span[0], span[1])
					}
					return s.Width(f32(30 * p))
				}))
			})
		}
	})
}

// keyPress is a shortcut shown as key caps when it is pressed.
type keyPress struct {
	at   float64
	keys []string
}

var keyPresses = []keyPress{
	{T.selectAll - 0.1, []string{"⌘", "A"}},
	{T.summon2 - 0.25, []string{"⌃", "⌥", "E"}},
	{T.replace2 - 0.15, []string{"⌘", "↩"}},
	{T.send2 - 0.15, []string{"↩"}},
	{T.summon3 - 0.25, []string{"⌃", "⌥", "E"}},
	{T.send3 - 0.15, []string{"↩"}},
}

func (v *vid) keys(x, y float64) {
	th := v.th
	for _, k := range keyPresses {
		v.during(k.at, k.at+0.8, func() {
			ui.Row().Style(abs(x, y), s.Gap(8),
				v.dyn(func(t float64) s.Attr {
					in := outCubic(prog(t, k.at, k.at+0.18))
					o := math.Min(in, 1-prog(t, k.at+0.6, k.at+0.8))
					return s.Of(s.Opacity(f32(o)), s.Pose(s.Transform{Y: f32(8 * (1 - in)), Scale: f32(0.94 + 0.06*in), OriginX: s.Frac(0)}))
				}),
			).Children(func() {
				for i, key := range k.keys {
					ui.Row().Style(s.MinWidth(46), s.Height(46), s.Padding(0, 12), s.Justify(s.Center), s.Align(s.Center),
						s.Radius(10), s.Background(th.keyBg), s.BorderWidth(1, 1, 3, 1), s.BorderColor(th.keyEdge),
						s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: s.RGBA(0, 0, 0, 0.16)}),
						v.dyn(func(t float64) s.Attr {
							// Each key goes down as it is pressed.
							p := math.Exp(-math.Max(0, t-k.at-0.08*float64(i))*10) * on(t >= k.at+0.08*float64(i))
							return s.Pose(s.Transform{Y: f32(2 * p)})
						}),
					).Children(func() {
						ui.Text(key).Style(s.FontSize(19), s.FontWeight(s.Medium), s.TextColor(th.keyText))
					})
				}
			})
		})
	}
}

func on(c bool) float64 {
	if c {
		return 1
	}
	return 0
}

// speech shows what the user says while Fettle listens, with the fillers
// it will drop muted.
func (v *vid) speech() {
	th := v.th
	a, b := T.listen+0.25, T.stop-0.35
	step := (b - a) / float64(len(spoken))
	v.during(T.listen, T.landed+0.5, func() {
		ui.Row().Style(abs(winMidX-270, 0), s.Width(540), s.Justify(s.Center),
			v.dyn(func(t float64) s.Attr {
				o := math.Min(prog(t, T.listen, T.listen+0.3), 1-prog(t, T.landed, T.landed+0.4))
				return s.Of(s.Top(f32(v.panel.bottom()+18)), s.Opacity(f32(o)))
			}),
		).Children(func() {
			ui.Row().Style(s.MaxWidth(540), s.Padding(12, 16), s.Gap(10), s.Align(s.Start), s.Radius(14),
				s.Background(th.win), s.BorderWidth(1), s.BorderColor(th.winEdge), s.Shadow(th.winShadow)).Children(func() {
				ui.Icon(micIcon).Style(s.Size(16), s.MarginTop(2), s.TextColor(th.accent), s.NoShrink(true))
				ui.DynamicOn(func() int { return int(math.Floor((v.t() - a) / step)) }, func(n int) {
					ui.RichText(func() {
						ui.Text("“").Style(s.TextColor(th.faint))
						for i, w := range spoken {
							if i > n {
								break
							}
							sp := " "
							if i == 0 {
								sp = ""
							}
							col := th.text
							if w.filler {
								col = th.faint
							}
							ui.Text(sp + w.word).Style(s.TextColor(col))
						}
						if n >= len(spoken)-1 {
							ui.Text("”").Style(s.TextColor(th.faint))
						}
					}).Style(s.FontSize(15), s.LineHeight(1.45), s.Italic(true))
				})
			})
		})
	})
}

var micIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="8.75" y="2.75" width="6.5" height="11.5" rx="3.25" fill="none" stroke="currentColor" stroke-width="1.9"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5v3.75" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/></svg>`))
