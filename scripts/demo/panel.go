package main

import (
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/prompts"
	"github.com/iyazerski/fettle/internal/settings"
	fui "github.com/iyazerski/fettle/internal/ui"
)

const (
	panelW    = 560.0
	levelRate = 20.0 // audio levels a second, as the recorder shows them
	levelsN   = 80
)

// panelSpans are when the panel is open, one per scene.
var panelSpans = [][2]float64{{T.panel1, T.replace1}, {T.summon2, T.replace2}, {T.summon3, T.replace3}}

// panelAt is where the panel opens in each scene: over the underlined word
// in Mail, as Fettle places it, and at the top of the screen when summoned.
func panelAt(scene int) (x, y float64) {
	if scene == 0 {
		return p1X, p1Y
	}
	return winMidX - panelW/2, 70
}

type panel struct {
	v    *vid
	st   *fui.State
	el   ui.Element
	prev snap
}

// snap is what the panel shows at a moment of the script.
type snap struct {
	source   string
	action   prompts.ActionKind
	status   fui.StatusKind
	answer   bool
	text     string
	dict     fui.DictationKind
	secs     int
	tick     int
	stopping bool
}

func snapAt(t float64) snap {
	const closing = 0.2 // the panel keeps its content while it fades out
	switch {
	case t >= T.panel1 && t < T.replace1+closing:
		return snap{source: mailSource, action: prompts.ActionFix, answer: true, status: fui.StatusDone, text: mailFixed}
	case t >= T.summon2 && t < T.replace2+closing:
		sn := snap{source: chatReply, action: prompts.ActionTranslate}
		switch {
		case t >= T.streamEnd:
			sn.answer, sn.status, sn.text = true, fui.StatusDone, chatSpanish
		case t >= T.stream:
			words := strings.Fields(chatSpanish)
			n := int(math.Ceil(prog(t, T.stream, T.streamEnd) * float64(len(words))))
			sn.answer, sn.status, sn.text = true, fui.StatusRunning, strings.Join(words[:n], " ")
		case t >= T.translate:
			sn.answer, sn.status = true, fui.StatusRunning
		}
		return sn
	case t >= T.summon3 && t < T.replace3+closing:
		sn := snap{action: prompts.ActionFix}
		switch {
		case t >= T.landed:
			sn.source = dmClean
			if t >= T.fixed3 {
				sn.answer, sn.status, sn.text = true, fui.StatusDone, dmClean
			} else if t >= T.fix3 {
				sn.answer, sn.status = true, fui.StatusRunning
			}
		case t >= T.listen:
			end := math.Min(t, T.stop)
			sn.dict = fui.DictationListening
			sn.secs = int(end - T.listen)
			sn.tick = int((end - T.listen) * levelRate)
			if t >= T.stop+0.15 {
				sn.dict = fui.DictationWriting
			} else if t >= T.stop {
				sn.stopping = true
			}
		}
		return sn
	}
	return snap{}
}

// fettle is Fettle's panel: the app's own view and state, set from the
// script at each frame.
func (v *vid) fettle() {
	th := v.th
	cfg := settings.Default()
	cfg.Onboarded = true
	cfg.Language = "Spanish"
	cfg.RewriteStyle = prompts.StyleFormal
	en := string(i18n.English)
	cfg.AppLanguage = &en
	if th.dark {
		cfg.Appearance = settings.AppearanceDark
	} else {
		cfg.Appearance = settings.AppearanceLight
	}
	p := &panel{v: v, st: fui.NewState(cfg, "", nil)}
	v.panel = p

	shadows := []s.BoxShadow{th.panelShadow}
	if th.dark {
		shadows = append(shadows, s.BoxShadow{Spread: 1, Color: th.panelEdge})
	}
	p.el = ui.Box().Style(
		s.Position(s.Absolute), s.Width(f32(panelW)), s.Radius(16), s.Background(th.panelBg),
		s.Shadow(shadows[0], shadows[1:]...),
		v.dyn(func(t float64) s.Attr {
			scene, o, in := 0, 0.0, 0.0
			for i, sp := range panelSpans {
				if f := fade(t, sp[0], sp[1], 0.14); f > 0 {
					scene, o = i, f
					in = outCubic(prog(t, sp[0], sp[0]+0.18))
				}
			}
			x, y := panelAt(scene)
			return s.Of(s.Left(f32(x)), s.Top(f32(y)), s.Opacity(f32(o)),
				s.Pose(s.Transform{Y: f32(-6 * (1 - in)), Scale: f32(0.985 + 0.015*in), OriginY: s.Frac(0)}))
		}),
	).Children(p.st.View)

	ui.Watch(func() snap { return snapAt(v.t()) }, func(n, _ snap) { p.apply(n) })
}

// bottom is the panel's bottom edge on the stage.
func (p *panel) bottom() float64 {
	_, y := panelAt(sceneAt(p.v.t()))
	return y + float64(p.el.Size().Get().Height)
}

func (p *panel) apply(n snap) {
	st := p.st
	prev := p.prev
	p.prev = n

	action := prompts.Fix()
	if n.action == prompts.ActionTranslate {
		action = prompts.Translate()
	}
	st.Draft.Source = n.source
	st.SourceSig.Set(n.source)
	switch {
	case !n.answer:
		st.Draft.Answer = nil
	case n.status == fui.StatusDone:
		st.Draft.Answered(action, fui.Complete(action, n.source, n.text, ""))
	default:
		st.Draft.Answered(action, fui.Status{Kind: n.status, Text: n.text})
	}
	took := time.Duration(n.secs)*time.Second + 500*time.Millisecond
	st.Dict = fui.DictationState{
		Kind:      n.dict,
		Stopping:  n.stopping,
		StartedAt: time.Now().Add(-took),
		Took:      took,
		Levels:    levels(n.tick),
	}

	bump := func(sig *ui.Signal[int]) { sig.Set(sig.Peek() + 1) }
	// Only what changed is made anew, as the app's own updates do.
	moved := prev
	moved.secs, moved.tick, moved.text = n.secs, n.tick, n.text
	if moved == n {
		if prev.text != n.text {
			bump(st.AnswerTick)
		}
		bump(st.DictTick)
		return
	}
	bump(st.Tick)
	bump(st.AnswerTick)
	bump(st.DictTick)
}

// levels are the recorder's last audio levels at sample tick: syllables
// rising and falling, with a breath between phrases.
func levels(tick int) []float32 {
	out := make([]float32, levelsN)
	for i := range out {
		k := tick - levelsN + 1 + i
		if k < 0 {
			continue
		}
		tk := float64(k) / levelRate
		syl := 0.5 + 0.5*math.Sin(tk*2*math.Pi*3.7+1.4*math.Sin(tk*1.3))
		phrase := 1.0
		for _, gap := range []float64{1.15, 2.55} {
			if d := math.Abs(tk - gap); d < 0.22 {
				phrase = 0.12 + 0.88*d/0.22
			}
		}
		noise := math.Mod(math.Sin(float64(k)*12.9898)*43758.5453, 1)
		noise = math.Abs(noise)
		out[i] = float32(clamp(phrase * (0.12 + 0.88*syl) * (0.45 + 0.55*noise)))
	}
	return out
}
