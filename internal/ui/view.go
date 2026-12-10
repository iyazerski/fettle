package ui

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/prompts"
)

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
		s.When(func() bool {
			_ = st.Tick.Get()
			return st.Page != PageSettings
		}, s.Padding(14), s.Gap(12)),
		s.When(func() bool {
			_ = st.Tick.Get()
			return st.Page == PageSettings
		}, s.Padding(0), s.Gap(0)),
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
	ui.Watch(st.Tick.Get, func(_, _ int) {
		st.syncWindowHeight(root.Size().Peek().Height)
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

func (st *State) mainView() {
	t := st.T()
	st.headerView(
		func() {
			ui.Icon(appIcon()).Style(s.Size(15), s.TextColor(s.Palette.Accent))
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
	if st.Dict.Kind == DictationListening || st.Dict.Kind == DictationWriting {
		if st.Dict.Kind == DictationListening && !st.Dict.Stopping {
			st.recorderView(func() {
				ui.PrimaryButton("").
					Label(t.StopDictating).
					Style(s.Size(26), s.Padding(0), s.Radius(7), s.Justify(s.Center), s.Align(s.Center)).
					OnClick(func() { st.Dictate() }).
					Children(func() {
						ui.Icon(iconMic).Style(s.Size(14))
					})
			})
		} else {
			st.recorderView(func() {
				ui.Row().Style(s.Size(26), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.FontSize(12))
				})
			})
		}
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
						h := s.Length(math.Round(2.0 + float64(lvl)*18.0))
						ui.Box().Style(s.Size(2, h), s.Radius(1), s.Background(s.Palette.Accent))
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
				ui.Icon(iconNib).Style(s.Size(13))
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
				ui.Icon(iconGlobe).Style(s.Size(13))
				ui.Text(t.Translate).Style(s.FontSize(13))
			})

		ui.Box().Style(s.Size(1, 14), s.Background(s.Palette.Border))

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
				ui.Icon(iconChevDn).Style(s.Size(11))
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
	st.Locale().SortLanguages(favs)
	st.Locale().SortLanguages(rest)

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
			ui.Box().Style(s.Size(s.Fill, 1), s.MarginY(3), s.Background(s.Palette.Border))
		}
		for _, name := range rest {
			st.languageRow(name, false, t)
		}
	})
}

func (st *State) languageRow(name string, fav bool, t *i18n.Strings) {
	current := st.Settings.Language == name
	ui.Row().Style(
		s.Size(s.Fill, 28),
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
				s.Size(22),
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
				ui.Icon(starIcon).Style(s.Size(13), s.TextColor(starColor))
			})

		ui.Text(t.Language(name)).Style(s.FontSize(13), s.Grow(1))
		if current {
			ui.Icon(iconCheck).Style(s.Size(13), s.TextColor(s.Palette.Accent))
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
				ui.Icon(iconPen).Style(s.Size(13))
				ui.Text(t.Rewrite).Style(s.FontSize(13))
			})

		ui.Box().Style(s.Size(1, 14), s.Background(s.Palette.Border))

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
					m.Item(t.Style(sty)).
						Checked(sty == cur).
						OnClick(func() { st.SetStyle(sty) })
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
				ui.Icon(iconChevDn).Style(s.Size(11))
			})
	})
}
