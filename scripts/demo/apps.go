package main

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/diff"
)

// run is a span of text in a host app: plain, underlined by Fettle, or
// just changed by it.
type run struct {
	text  string
	mark  bool
	added bool
}

// sourceRuns underlines what Fettle's own diff of the fix removes, as its
// underlines do.
func sourceRuns(src, fixed string) []run {
	var out []run
	for _, p := range diff.Words(src, fixed) {
		switch p.Kind {
		case diff.Same:
			out = append(out, run{text: p.Text})
		case diff.Removed:
			lead := p.Text[:len(p.Text)-len(strings.TrimLeft(p.Text, " "))]
			core := strings.TrimSpace(p.Text)
			trail := p.Text[len(lead)+len(core):]
			out = append(out, run{text: lead}, run{text: core, mark: true}, run{text: trail})
		}
	}
	return out
}

func fixedRuns(src, fixed string) []run {
	var out []run
	for _, p := range diff.Words(src, fixed) {
		switch p.Kind {
		case diff.Same:
			out = append(out, run{text: p.Text})
		case diff.Added:
			out = append(out, run{text: p.Text, added: true})
		}
	}
	return out
}

// upTo cuts runs after n bytes, as typed so far.
func upTo(runs []run, n int) []run {
	var out []run
	for _, r := range runs {
		if n <= 0 {
			break
		}
		if len(r.text) > n {
			r.text = r.text[:n]
		}
		n -= len(r.text)
		out = append(out, r)
	}
	return out
}

// typed is how many bytes of text are typed at t, a little unevenly, as a
// person types.
func typed(text string, t, a, b float64) int {
	p := prog(t, a, b)
	p = p + 0.015*math.Sin(p*37)*p*(1-p)*4
	return int(math.Round(clamp(p) * float64(len(text))))
}

func (v *vid) caretOn(t, typingEnd float64) bool {
	if t < typingEnd+0.1 {
		return true
	}
	return math.Mod(t-typingEnd, 1.0) < 0.55
}

// paragraph draws runs with Fettle's underlines, a fading highlight on
// what it changed, and a caret.
func (v *vid) paragraph(runs []run, caret bool, underline func() float64, highlight func() float64, size, lh float32) {
	th := v.th
	ui.RichText(func() {
		for _, r := range runs {
			el := ui.Text(r.text)
			switch {
			case r.mark:
				el.Style(s.Underline(true), s.DecorationThickness(2), s.UnderlineOffset(4),
					s.Dynamic(func() s.Attr { return s.DecorationColor(th.underline.Alpha(f32(underline()))) }))
			case r.added:
				el.Style(s.Dynamic(func() s.Attr { return s.TextBackground(th.added.Alpha(f32(highlight()))) }))
			}
		}
		if caret {
			ui.Text("\u200a").Style(s.Background(th.caret), s.Padding(0, 0.6))
		}
	}).Style(s.FontSize(size), s.LineHeight(lh), s.TextColor(th.text))
}

func (v *vid) mail() {
	src := sourceRuns(mailSource, mailFixed)
	fix := fixedRuns(mailSource, mailFixed)
	local := func(t float64) float64 {
		if t >= T.end-0.6 {
			return 0
		}
		return t
	}
	v.during(-1, T.s1[1]+0.4, func() { v.mailWindow(src, fix, local) })
	v.during(T.end-0.6, T.end+1, func() { v.mailWindow(src, fix, local) })
}

func (v *vid) mailWindow(src, fix []run, local func(float64) float64) {
	th := v.th
	opacity := func(t float64) float64 {
		if t >= T.end-0.6 {
			return prog(t, T.end-0.5, T.end)
		}
		return 1 - prog(t, T.s1[1]-0.2, T.s1[1]+0.2)
	}
	v.window(opacity, func() {
		ui.Text("New Message").Style(s.FontSize(13), s.FontWeight(s.Weight(600)), s.TextColor(th.muted))
	}, func() {
		field := func(label, value string) {
			ui.Row().Style(s.Size(s.Fill, 38), s.Padding(0, 24), s.Gap(8), s.Align(s.Center),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
				ui.Text(label).Style(s.FontSize(13.5), s.TextColor(th.faint))
				ui.Text(value).Style(s.FontSize(13.5), s.TextColor(th.text))
			})
		}
		field("To:", "Sarah Chen")
		field("Subject:", "Q3 report")
		ui.Box().Style(s.Width(s.Fill), s.Padding(22, 24)).Children(func() {
			type key struct {
				n     int
				fixed bool
				caret bool
			}
			ui.DynamicOn(func() key {
				t := local(v.t())
				if t >= T.replace1+0.1 {
					return key{fixed: true, caret: v.caretOn(t, T.replace1+0.1)}
				}
				return key{n: typed(mailSource, t, T.typeA, T.typeB), caret: t >= T.typeA-0.3 && v.caretOn(t, T.typeB)}
			}, func(k key) {
				if k.fixed {
					v.paragraph(fix, k.caret, func() float64 { return 0 }, func() float64 {
						t := local(v.t())
						return 1 - prog(t, T.replace1+0.9, T.replace1+1.6)
					}, 15.5, 1.65)
					return
				}
				v.paragraph(upTo(src, k.n), k.caret, func() float64 {
					return prog(local(v.t()), T.underline, T.underline+0.25)
				}, func() float64 { return 0 }, 15.5, 1.65)
			})
		})
	})
}

type message struct {
	who, initials, color, time, text string
}

var (
	priyaMsg  = message{"Priya Shah", "PS", "#0ea5e9", "10:02 AM", "Kickoff notes are in the shared folder. Thanks, everyone!"}
	carlosMsg = message{"Carlos Vega", "CV", "#f97316", "10:24 AM", chatIncoming}
	alexMsg   = message{"Alex Rivera", "AR", "#10b981", "10:31 AM", dmIncoming}
)

func myMsg(text string) message {
	return message{"Jordan Kim", "JK", "#158195", "10:33 AM", text}
}

func (v *vid) chat() {
	opacity := func(t float64) float64 {
		return math.Min(prog(t, T.s1[1]-0.2, T.s1[1]+0.2), 1-prog(t, T.end-0.5, T.end))
	}
	v.during(T.s1[1]-0.2, T.end, func() {
		th := v.th
		v.window(opacity, func() {
			ui.Row().Style(s.Width(300), s.Height(24), s.Radius(6), s.Background(th.field), s.BorderWidth(1), s.BorderColor(th.line),
				s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Text("Search Acme").Style(s.FontSize(12), s.TextColor(th.faint))
			})
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				v.sidebar()
				ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.DynamicOn(func() bool { return v.t() >= T.openDM }, func(dm bool) {
						if dm {
							v.channel("Alex Rivera", "", []message{alexMsg}, T.replace3+0.1, T.send3, dmClean, "Message Alex Rivera", 0, 0)
						} else {
							v.channel("# madrid-launch", "4 members", []message{priyaMsg, carlosMsg}, T.replace2+0.1, T.send2, chatSpanish, "Message #madrid-launch", T.type2A, T.type2B)
						}
					})
				})
			})
		})
	})
}

func (v *vid) sidebar() {
	th := v.th
	ui.Column().Style(s.Width(206), s.Height(s.Fill), s.Padding(14, 10), s.Gap(2), s.Background(th.side),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(th.line)).Children(func() {
		ui.Text("Acme").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(th.text), s.Padding(2, 8), s.MarginBottom(10))
		section := func(name string) {
			ui.Text(name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(th.faint), s.Padding(10, 8, 4, 8))
		}
		item := func(label string, selected func(t float64) bool, dot string) {
			ui.Row().Style(s.Size(s.Fill, 28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Radius(6),
				v.dyn(func(t float64) s.Attr {
					if selected(t) {
						return s.Of(s.Background(th.sideSel), s.TextColor(th.sideSelText), s.FontWeight(s.Weight(600)))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(th.muted))
				})).Children(func() {
				if dot != "" {
					ui.Box().Style(s.Size(8), s.Radius(4), s.Background(s.Hex(dot)))
				}
				ui.Text(label).Style(s.FontSize(13.5))
			})
		}
		never := func(float64) bool { return false }
		section("Channels")
		item("# general", never, "")
		item("# design", never, "")
		item("# madrid-launch", func(t float64) bool { return t < T.openDM }, "")
		item("# engineering", never, "")
		section("Direct messages")
		item("Alex Rivera", func(t float64) bool { return t >= T.openDM }, "#10b981")
		item("Carlos Vega", never, "#10b981")
		item("Priya Shah", never, "#9ca3af")
	})
}

// channel is a conversation: its messages, the reply sent at send, and
// the composer, holding what is typed and what Fettle puts back.
func (v *vid) channel(name, sub string, msgs []message, pasted, send float64, reply, placeholder string, typeA, typeB float64) {
	th := v.th
	state := func(t float64) composerKey {
		switch {
		case t >= send:
			return composerKey{}
		case t >= pasted:
			return composerKey{text: reply, caret: v.caretOn(t, pasted)}
		case typeB > 0 && t >= T.selectAll:
			return composerKey{text: chatReply, selected: true}
		case typeB > 0 && t >= typeA:
			return composerKey{text: chatReply, n: typed(chatReply, t, typeA, typeB), caret: v.caretOn(t, typeB)}
		}
		return composerKey{}
	}
	ui.Row().Style(s.Size(s.Fill, 50), s.Padding(0, 20), s.Gap(10), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.line)).Children(func() {
		ui.Text(name).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(th.text))
		if sub != "" {
			ui.Text(sub).Style(s.FontSize(12.5), s.TextColor(th.faint))
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Justify(s.End), s.Padding(0, 20, 6, 20), s.Gap(14), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(th.line))
			ui.Text("Today").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(th.faint))
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(th.line))
		})
		for _, m := range msgs {
			v.message(m, nil)
		}
		v.during(send, T.end, func() {
			v.message(myMsg(reply), func(t float64) s.Attr {
				in := outCubic(prog(t, send, send+0.25))
				return s.Of(s.Opacity(f32(in)), s.Pose(s.Transform{Y: f32(10 * (1 - in))}))
			})
		})
	})
	ui.Column().Style(s.Width(s.Fill), s.Padding(4, 20, 18, 20)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(82), s.Radius(10), s.Background(th.field), s.BorderWidth(1), s.BorderColor(th.fieldEdge),
			s.Padding(12, 14, 8, 14), s.Gap(8)).Children(func() {
			ui.DynamicOn(func() composerKey { return state(v.t()) }, func(k composerKey) {
				if k.text == "" {
					ui.Text(placeholder).Style(s.FontSize(14.5), s.LineHeight(1.45), s.TextColor(th.faint))
					return
				}
				text := k.text
				if k.n > 0 {
					text = text[:k.n]
				}
				if k.selected {
					ui.RichText(func() {
						ui.Text(text).Style(s.TextBackground(th.selection))
					}).Style(s.FontSize(14.5), s.LineHeight(1.45), s.TextColor(th.text))
					return
				}
				v.paragraph([]run{{text: text}}, k.caret, nil, nil, 14.5, 1.45)
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
				for _, g := range []string{"+", "Aa", "@"} {
					ui.Text(g).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(th.faint))
				}
				ui.Spacer()
				ui.Row().Style(s.Size(28, 24), s.Radius(6), s.Justify(s.Center), s.Align(s.Center), v.dyn(func(t float64) s.Attr {
					if state(t).text != "" {
						return s.Background(s.Hex("#16a34a"))
					}
					return s.Background(th.line)
				})).Children(func() {
					ui.Icon(sendIcon).Style(s.Size(14), s.TextColor(s.Hex("#ffffff")))
				})
			})
		})
	})
}

type composerKey struct {
	n               int
	text            string
	selected, caret bool
}

func (v *vid) message(m message, anim func(t float64) s.Attr) {
	th := v.th
	attrs := []s.Attr{s.Width(s.Fill), s.Gap(12), s.Align(s.Start)}
	if anim != nil {
		attrs = append(attrs, v.dyn(anim))
	}
	ui.Row().Style(attrs...).Children(func() {
		ui.Row().Style(s.Size(36), s.Radius(8), s.Background(s.Hex(m.color)), s.Justify(s.Center), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Text(m.initials).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
		})
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
				ui.Text(m.who).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(th.text))
				ui.Text(m.time).Style(s.FontSize(11.5), s.TextColor(th.faint))
			})
			ui.Text(m.text).Style(s.FontSize(14.5), s.LineHeight(1.45), s.TextColor(th.text))
		})
	})
}

var sendIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 12l16-8-6 16-2.5-6.5z" fill="currentColor"/></svg>`))
