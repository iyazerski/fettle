package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/diff"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/prompts"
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

func (st *State) View() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if st.shortcutRecording {
			return
		}
		if st.LangPickerOpen.Peek() {
			st.LangPickerOpen.Set(false)
			return
		}
		if st.StylePickerOpen.Peek() {
			st.StylePickerOpen.Set(false)
			return
		}
		if st.Page == PageSettings {
			st.Back()
			return
		}
		st.Hide()
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { st.OpenSettings() })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { st.Hide() })
	ui.Shortcut(ui.Cmd, ui.KeyQ, func() { st.quitApp() })
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if st.Page == PageMain {
			st.ReplaceResult()
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key1, func() {
		if st.Page == PageMain {
			st.StartAction(prompts.Fix())
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		if st.Page == PageMain {
			st.StartAction(prompts.Translate())
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key3, func() {
		if st.Page == PageMain {
			st.StartAction(prompts.Rewrite(st.Settings.RewriteStyle))
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyC, func() {
		if st.Page == PageMain {
			st.CopyResult()
		}
	})

	root := ui.Themed(func() *ui.Theme {
		_ = st.Tick.Get()
		return st.activeTheme()
	}).Style(
		s.Width(s.Fill),
		s.Radius(16),
		s.Padding(14),
		s.Gap(12),
		s.When(func() bool {
			_ = st.Tick.Get()
			return !st.IsDark()
		}, border(1, s.RGBA(0, 0, 0, 0.1))),
	).Children(func() {
		ui.Dynamic(func() {
			_ = st.Tick.Get()
			switch st.Page {
			case PageMain:
				st.mainView()
			case PageSettings:
				st.settingsView()
			case PageOnboarding:
				st.onboardingView()
			}
		})
	})

	ui.Watch(root.Size().Get, func(sz, _ ui.Size) {
		st.syncWindowHeight(sz.Height)
	})
	ui.Watch(st.LangPickerOpen.Get, func(_, _ bool) {
		st.syncWindowHeight(root.Size().Peek().Height)
	})
	ui.Watch(st.StylePickerOpen.Get, func(_, _ bool) {
		st.syncWindowHeight(root.Size().Peek().Height)
	})
}

func (st *State) syncWindowHeight(contentH float32) {
	if contentH <= 0 {
		return
	}
	extra := 0
	if st.LangPickerOpen.Peek() || st.StylePickerOpen.Peek() {
		extra = languagesMaxH + 40
	}
	st.resizeToContent(int(math.Ceil(float64(contentH))) + extra)
}

func (st *State) headerView(lead func(), title string, tools func()) {
	t := st.T()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(6),
	).Children(func() {
		if lead != nil {
			lead()
		}
		ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Weight(600)))
		ui.Spacer()
		if tools != nil {
			tools()
		}
		iconBtn(iconClose, t.Hide+" (Esc)", false, func() { st.Hide() })
	})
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

func (st *State) mainView() {
	t := st.T()
	st.headerView(
		func() {
			ic := iconSparkle
			if appinfo.Dev {
				ic = iconHammer
			}
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
		},
		appinfo.Name(),
		func() {
			iconBtn(iconGear, t.Settings+" (⌘,)", false, func() { st.OpenSettings() })
			pinTip := t.Pin
			if st.Pinned {
				pinTip = t.Unpin
			}
			iconBtn(iconPin, pinTip, st.Pinned, func() { st.TogglePin() })
		},
	)

	st.sourceView()

	if st.Draft.Notice != "" {
		noteView(st.Draft.Notice, false)
	}

	st.actionsView()

	ui.Dynamic(func() {
		_ = st.AnswerTick.Get()
		if st.Draft.Answer != nil {
			st.answerView(st.Draft.Answer)
		}
	})
}

func (st *State) sourceView() {
	t := st.T()
	switch st.Dict.Kind {
	case DictationListening:
		if st.Dict.Stopping {
			st.recorderView(func() {
				ui.Row().Style(s.Width(26), s.Height(26), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.FontSize(12))
				})
			})
			return
		}
		st.recorderView(func() {
			ui.PrimaryButton("").
				Label(t.StopDictating).
				Style(s.Width(26), s.Height(26), s.Padding(0), s.Radius(7), s.Justify(s.Center), s.Align(s.Center)).
				OnClick(func() { st.Dictate() }).
				Children(func() {
					ui.Icon(iconMic).Style(s.Width(14), s.Height(14))
				})
		})
		return
	case DictationWriting:
		st.recorderView(func() {
			ui.Row().Style(s.Width(26), s.Height(26), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.FontSize(12))
			})
		})
		return
	}

	asking := st.Dict.Kind == DictationAsking
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Start),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Border),
		s.Padding(4, 6),
		s.Gap(4),
	).Children(func() {
		ta := ui.TextAreaBase(st.SourceSig).
			Placeholder(t.Placeholder).
			Lines(2, 8).
			OnChange(func() {
				st.Draft.Source = st.SourceSig.Peek()
			}).
			OnSubmit(func() {
				if st.Draft.Answer != nil && st.Draft.Answer.Status.Kind == StatusDone {
					st.ReplaceResult()
				} else {
					st.StartAction(prompts.Fix())
				}
			})
		ta.FocusRing(false).Style(
			s.Grow(1),
			s.MinHeight(48),
			s.Padding(4, 4),
			s.FontSize(13.5),
			s.LineHeight(1.45),
			s.Background(s.Transparent),
			border(0, s.Transparent),
		)

		ui.Row().Style(s.Gap(2), s.PaddingTop(2), s.NoShrink(true)).Children(func() {
			micBtn := iconBtn(iconMic, t.Dictate, false, func() { st.Dictate() })
			if asking {
				micBtn.Disabled(true)
			}
			ui.Show(func() bool { return st.SourceSig.Get() != "" }, func() {
				iconBtn(iconClose, t.Clear, false, func() { st.ClearSource() })
			})
		})
	})
}

func (st *State) recorderView(trailing func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.MinHeight(56),
		s.Padding(6, 10),
		s.Gap(10),
		s.Align(s.Center),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Accent),
	).Children(func() {
		// Isolate live waveform + timer updates inside Dynamic so the trailing
		// stop button is never torn down mid-click by audio level ticks.
		ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Dynamic(func() {
				_ = st.DictTick.Get()
				took := st.Dict.Took
				if st.Dict.Kind == DictationListening && !st.Dict.Stopping {
					took = time.Since(st.Dict.StartedAt)
				}
				secs := int(took.Seconds())
				ui.Row().Style(
					s.Grow(1),
					s.Height(22),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
				).Children(func() {
					for _, lvl := range st.Dict.Levels {
						h := float32(math.Round(2.0 + float64(lvl)*18.0))
						ui.Box().Style(s.Width(2), s.Height(h), s.Radius(1), s.Background(s.Palette.Accent))
					}
				})
				ui.Text(fmt.Sprintf("%d:%02d", secs/60, secs%60)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			})
		})
		trailing()
	})
}

func (st *State) actionsView() {
	t := st.T()
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
	).Children(func() {
		ui.PrimaryButton("").
			Style(s.Radius(14), s.Padding(5, 12), s.Gap(6), s.Align(s.Center)).
			OnClick(func() { st.StartAction(prompts.Fix()) }).
			Children(func() {
				ui.Icon(iconSparkle).Style(s.Width(13), s.Height(13))
				ui.Text(t.Fix).Style(s.FontSize(13), s.FontWeight(s.Medium))
			})

		st.translateControl()
		st.rewriteControl()
	})
}

func (st *State) translateControl() {
	t := st.T()
	var anchor ui.Element
	ui.Row().Style(
		s.Radius(14),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Border),
		s.Align(s.Center),
		s.Padding(0, 2),
	).Children(func() {
		ui.ButtonBase().
			Label(t.Translate).
			Style(
				s.Direction(s.Horizontal),
				s.Padding(5, 10),
				s.Gap(5),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.Text.Alpha(0.78)),
				s.Hover(s.TextColor(s.Palette.Text)),
			).
			OnClick(func() { st.StartAction(prompts.Translate()) }).
			Children(func() {
				ui.Icon(iconGlobe).Style(s.Width(13), s.Height(13))
				ui.Text(t.Translate).Style(s.FontSize(13))
			})

		ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border))

		anchor = ui.ButtonBase().
			Label(t.TranslationLanguage).
			Style(
				s.Direction(s.Horizontal),
				s.Padding(5, 9),
				s.Gap(4),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.TextColor(s.Palette.Text)),
			).
			OnClick(func() {
				st.LangPickerOpen.Set(!st.LangPickerOpen.Peek())
				st.bump()
			}).
			Children(func() {
				ui.Text(t.Language(st.Settings.Language)).Style(s.FontSize(12.5))
				ui.Icon(iconChevDn).Style(s.Width(11), s.Height(11))
			})
	})

	ui.Popover(anchor, st.LangPickerOpen, func(panel ui.Element) {
		panel.Style(
			s.Padding(4),
			s.Radius(10),
			s.Width(240),
			s.Background(s.Palette.Background),
			border(1, s.Palette.Border),
		)
		st.languageListView()
	})
}

func (st *State) languageListView() {
	t := st.T()
	favs, rest := st.Settings.PartitionLanguages()
	st.Locale().SortLanguages(favs, nil)
	st.Locale().SortLanguages(rest, nil)

	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxHeight(languagesMaxH),
		s.Overflow(s.Scroll),
		s.Gap(2),
	).Children(func() {
		if len(favs) > 0 {
			for _, name := range favs {
				st.languageRow(name, true, t)
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.MarginY(3), s.Background(s.Palette.Border))
		}
		for _, name := range rest {
			st.languageRow(name, false, t)
		}
	})
}

func (st *State) languageRow(name string, fav bool, t *i18n.Strings) {
	current := st.Settings.Language == name
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(28),
		s.Padding(0, 4),
		s.Gap(6),
		s.Align(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	).OnClick(func() {
		st.SetLanguage(name)
	}).Children(func() {
		starTip := t.AddFavourite
		starIcon := iconStar
		starColor := s.Palette.TextMuted
		if fav {
			starTip = t.RemoveFavourite
			starIcon = iconStarOn
			starColor = s.Hex("#eab308")
		}
		ui.Button("").
			Label(starTip).
			Style(
				s.Width(22),
				s.Height(22),
				s.Padding(0),
				s.Radius(4),
				s.Background(s.Transparent),
				border(0, s.Transparent),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Hover(s.Background(s.Palette.SurfacePressed)),
			).
			OnClick(func() {
				st.ToggleFavourite(name)
			}).
			Children(func() {
				ui.Icon(starIcon).Style(s.Width(13), s.Height(13), s.TextColor(starColor))
			})

		ui.Text(t.Language(name)).Style(s.FontSize(13), s.Grow(1))
		if current {
			ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
		}
	})
}

func (st *State) rewriteControl() {
	t := st.T()
	cur := st.Settings.RewriteStyle

	ui.Row().Style(
		s.Radius(14),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Border),
		s.Align(s.Center),
		s.Padding(0, 2),
	).Children(func() {
		ui.ButtonBase().
			Label(t.Rewrite).
			Style(
				s.Direction(s.Horizontal),
				s.Padding(5, 10),
				s.Gap(5),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.Text.Alpha(0.78)),
				s.Hover(s.TextColor(s.Palette.Text)),
			).
			OnClick(func() { st.StartAction(prompts.Rewrite(cur)) }).
			Children(func() {
				ui.Icon(iconPen).Style(s.Width(13), s.Height(13))
				ui.Text(t.Rewrite).Style(s.FontSize(13))
			})

		ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border))

		ui.ButtonBase().
			Label(t.RewriteStyle).
			Style(
				s.Direction(s.Horizontal),
				s.Padding(5, 9),
				s.Gap(4),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.TextMuted),
				s.Hover(s.TextColor(s.Palette.Text)),
			).
			PopoverMenuButton(func(m *ui.Menu) {
				for _, sty := range prompts.AllStyles {
					if sty == prompts.StyleShorter {
						m.Separator()
					}
					picked := sty
					m.Item(t.Style(picked)).
						Checked(picked == cur).
						OnClick(func() { st.SetStyle(picked) })
				}
			}, ui.PopoverMenuButtonOptions{
				Open: st.StylePickerOpen,
				Panel: s.Of(
					s.Background(s.Palette.Background),
					border(1, s.Palette.Border),
					s.Radius(10),
				),
			}).
			Children(func() {
				ui.Text(t.Style(cur)).Style(s.FontSize(12.5))
				ui.Icon(iconChevDn).Style(s.Width(11), s.Height(11))
			})
	})
}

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
			changeIdx := np.Change
			switch piece.Kind {
			case diff.Same:
				ui.Text(piece.Text)
			case diff.Removed:
				run := ui.Text(piece.Text).Style(
					s.TextColor(delFG),
					s.Background(delBG),
					s.Strikethrough(true),
					s.Padding(0, 2),
					s.Radius(3),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.RGBA(239, 68, 68, 0.35))),
				)
				if changeIdx >= 0 {
					idx := changeIdx
					run.Tooltip(t.KeepOriginal).OnClick(func() {
						st.KeepChange(idx, diff.Removed)
					})
				}
			case diff.Added:
				run := ui.Text(piece.Text).Style(
					s.TextColor(addFG),
					s.Background(addBG),
					s.FontWeight(s.Medium),
					s.Padding(0, 2),
					s.Radius(3),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.RGBA(34, 197, 94, 0.35))),
				)
				if changeIdx >= 0 {
					idx := changeIdx
					run.Tooltip(t.KeepChange).OnClick(func() {
						st.KeepChange(idx, diff.Added)
					})
				}
			}
		}
	}).Selectable().Style(s.FontSize(13.5), s.LineHeight(1.5))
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
