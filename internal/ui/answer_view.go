package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/prompts"
)

func (st *State) answerView(ans *Answer) {
	t := st.T()
	running := ans.Status.Kind == StatusRunning
	lang := t.Language(st.Settings.Language)
	var title string
	var glyph *ui.SVG
	switch ans.Action.Kind {
	case prompts.ActionFix:
		glyph = iconSparkle
		if running {
			title = t.Fixing
		} else {
			title = t.Fixed
		}
	case prompts.ActionTranslate:
		glyph = iconGlobe
		if running {
			title = i18n.Fill(t.Translating, lang)
		} else {
			title = i18n.Fill(t.Translation, lang)
		}
	case prompts.ActionRewrite:
		glyph = iconPen
		if running {
			title = t.Rewriting
		} else {
			title = i18n.Fill(t.Rewritten, t.Style(ans.Action.Style))
		}
	}

	changed := ans.Status.Kind == StatusDone && diff.Changed(ans.Status.Changes)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(10),
		s.Padding(12),
		s.Radius(12),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Border),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(glyph).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Weight(600)))
			if running {
				ui.Spinner().Style(s.FontSize(11))
			}
			ui.Spacer()
			if running {
				ui.Button("").
					Style(s.Background(s.Transparent), border(0, s.Transparent), s.Padding(3, 8), s.Gap(5), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { st.Stop() }).
					Children(func() {
						ui.Icon(iconStop).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(t.Stop).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
					})
			}
			if changed {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(t.ShowChanges).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Switch(st.ShowChangesSig, "").OnClick(func() {
						st.ToggleShowChanges(st.ShowChangesSig.Peek())
					})
				})
			}
		})

		dividerView()

		switch ans.Status.Kind {
		case StatusFailed:
			noteView(ans.Status.Err, true)
		case StatusStopped:
			noteView(t.Stopped, true)
		case StatusRunning:
			if strings.TrimSpace(ans.Status.Text) == "" {
				ui.Text(t.Thinking).Style(s.FontSize(13.5), s.TextColor(s.Palette.TextMuted))
			} else {
				scrollBox(func() {
					ui.Text(ans.Status.Text).Selectable().Style(s.FontSize(13.5), s.LineHeight(1.45))
				})
			}
		case StatusDone:
			if ans.Action.Kind == prompts.ActionFix && !changed {
				noteView(t.NothingToFix, false)
			} else if changed && st.Draft.ShowChanges {
				scrollBox(func() {
					st.diffTextView(ans.Status.Changes)
				})
			} else {
				scrollBox(func() {
					ui.Text(ans.Status.Text).Selectable().Style(s.FontSize(13.5), s.LineHeight(1.45))
				})
			}
		}

		if ans.Status.Kind == StatusDone {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spacer()
				copyLabel := t.Copy
				copyIcon := iconCopy
				if ans.Status.Copied {
					copyLabel = t.Copied
					copyIcon = iconCheck
				}
				ui.Button("").
					Style(s.Radius(14), s.Padding(5, 12), s.Gap(6), s.Align(s.Center)).
					OnClick(func() { st.CopyResult() }).
					Children(func() {
						ui.Icon(copyIcon).Style(s.Width(13), s.Height(13))
						ui.Text(copyLabel).Style(s.FontSize(13))
					})

				ui.PrimaryButton("").
					Tooltip(t.ReplaceHelp).
					Style(s.Radius(14), s.Padding(5, 12), s.Gap(6), s.Align(s.Center)).
					OnClick(func() { st.ReplaceResult() }).
					Children(func() {
						ui.Icon(iconReplace).Style(s.Width(13), s.Height(13))
						ui.Text(t.Replace).Style(s.FontSize(13), s.FontWeight(s.Medium))
					})
			})
		}
	})
}

func (st *State) diffTextView(changes []diff.Piece) {
	t := st.T()
	dark := st.IsDark()

	var delFG, delBG, addFG, addBG s.Color
	if dark {
		delFG = s.Hex("#fca5a5")
		delBG = s.RGBA(239, 68, 68, 0.22)
		addFG = s.Hex("#86efac")
		addBG = s.RGBA(34, 197, 94, 0.22)
	} else {
		delFG = s.Hex("#b91c1c")
		delBG = s.RGBA(239, 68, 68, 0.15)
		addFG = s.Hex("#15803d")
		addBG = s.RGBA(34, 197, 94, 0.17)
	}

	numbered := diff.Numbered(changes)
	ui.RichText(func() {
		prev := diff.Same
		for _, np := range numbered {
			if prev == diff.Removed && np.Piece.Kind == diff.Added {
				ui.Text("\u2009")
			}
			prev = np.Piece.Kind
			piece := np.Piece
			switch piece.Kind {
			case diff.Same:
				ui.Text(piece.Text)
			case diff.Removed:
				ui.Text(piece.Text).
					Tooltip(t.KeepOriginal).
					Style(
						s.TextColor(delFG),
						s.Background(delBG),
						s.Strikethrough(true),
						s.Padding(0, 2),
						s.Radius(3),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.RGBA(239, 68, 68, 0.35))),
					).
					OnClick(func() { st.KeepChange(np.Change, diff.Removed) })
			case diff.Added:
				ui.Text(piece.Text).
					Tooltip(t.KeepChange).
					Style(
						s.TextColor(addFG),
						s.Background(addBG),
						s.FontWeight(s.Medium),
						s.Padding(0, 2),
						s.Radius(3),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(s.RGBA(34, 197, 94, 0.35))),
					).
					OnClick(func() { st.KeepChange(np.Change, diff.Added) })
			}
		}
	}).Selectable().Style(s.FontSize(13.5), s.LineHeight(1.5))
}
