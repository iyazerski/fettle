package ui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/llm"
	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/settings"
)

const (
	authorName = "Ihar Yazerski"
	authorURL  = "https://buymeacoffee.com/iyazerski"
	repoURL    = "https://github.com/iyazerski/fettle"
	licenseURL = "https://github.com/iyazerski/fettle/blob/main/LICENSE"
	noticesURL = "https://github.com/iyazerski/fettle/blob/main/THIRD_PARTY_LICENSES.md"

	settingsSidebarW = 172
	settingsLabelW   = 104
)

// onSignalChange invokes fn only when read() changes after initial mount.
func onSignalChange[T comparable](read func() T, fn func(T)) {
	mounted := false
	ui.Watch(read, func(v, _ T) {
		if !mounted {
			mounted = true
			return
		}
		fn(v)
	})
}

func (st *State) settingsView() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.MinHeight(settingsMinH),
		s.Align(s.Stretch),
	).Children(func() {
		st.settingsSidebar()
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		st.settingsContent()
	})
}

func (st *State) sidebarBg() s.Color {
	if st.IsDark() {
		return s.Hex("#19191e")
	}
	return s.Hex("#f6f6f8")
}

func (st *State) accentSoftBg() s.Color {
	if st.IsDark() {
		return s.RGBA(21, 129, 149, 0.18)
	}
	return s.RGBA(12, 105, 122, 0.12)
}

func (st *State) pillBg() s.Color {
	if st.IsDark() {
		return s.RGBA(255, 255, 255, 0.065)
	}
	return s.RGBA(0, 0, 0, 0.055)
}

func (st *State) settingsSidebar() {
	t := st.T()
	modelSub := t.OnDevice
	if cur, ok := st.Settings.Model(); ok {
		if cur != "" {
			modelSub = cur
		} else if st.Settings.Provider == settings.ProviderChatGPT {
			modelSub = t.ChatGPTPlan
		} else {
			modelSub = "API"
		}
	}
	_, _, miss := llm.BackendWithModel(st.Settings, st.OnDevice)
	modelReady := miss.Kind == llm.MissingNone

	ui.Column().Style(
		s.Width(settingsSidebarW),
		s.NoShrink(true),
		s.Background(st.sidebarBg()),
		s.Radius(16, 0, 0, 16),
		s.Padding(12, 9, 10, 9),
		s.Gap(10),
	).Children(func() {
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(6),
			s.Padding(0, 2),
		).Children(func() {
			iconBtn(iconBack, t.Back, false, func() { st.Back() })
			ui.Text(t.Settings).Style(s.FontSize(13.5), s.FontWeight(s.Weight(600)))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Grow(1)).Children(func() {
			st.sidebarItem(SettingsWriting, iconNib, t.Writing, "", "", s.Transparent)
			st.sidebarItem(SettingsVocabulary, iconBook, t.Vocabulary, "", strconv.Itoa(len(st.Settings.CustomVocabulary)), s.Transparent)

			modelDot := s.Transparent
			if modelReady {
				modelDot = s.Hex("#22c55e")
			}
			st.sidebarItem(SettingsModel, iconCPU, t.Model, modelSub, "", modelDot)

			genDot := s.Transparent
			if !st.Trusted {
				genDot = s.Hex("#f59e0b")
			}
			st.sidebarItem(SettingsGeneral, iconSliders, t.General, "", "", genDot)
		})

		dividerView()

		aboutDot := s.Transparent
		if st.Update.Kind == UpdateAvailable {
			aboutDot = s.Palette.Accent
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			st.sidebarItem(SettingsAbout, iconInfo, t.About, fmt.Sprintf("%s %s", appinfo.Name(), appinfo.Version), "", aboutDot)
			ui.Button("").Label(t.Quit).
				Style(
					s.Width(s.Fill), s.Padding(9), s.Gap(8), s.Radius(8),
					s.Justify(s.Start), s.Align(s.Center),
					s.Background(s.Transparent), border(0, s.Transparent),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				).
				Disabled(st.Update.Kind == UpdateInstalling).
				OnClick(st.quitApp).
				Children(func() {
					ui.Icon(iconPower).Style(s.Size(14), s.TextColor(s.Palette.TextMuted))
					ui.Text(t.Quit).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
				})
		})
	})
}

func (st *State) sidebarItem(tab SettingsTab, ic *ui.SVG, label, sub, badge string, dot s.Color) {
	active := st.SettingsTab == tab
	row := ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(7, 9),
		s.Gap(8),
		s.Align(s.Center),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		st.SelectSettingsTab(tab)
	})

	if active {
		row.Style(s.Background(st.accentSoftBg()))
	} else {
		row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}

	row.Children(func() {
		iconColor := s.Palette.TextMuted
		labelColor := s.Palette.TextMuted
		if active {
			iconColor = s.Palette.Accent
			labelColor = s.Palette.Text
		}
		ui.Icon(ic).Style(s.Size(14), s.TextColor(iconColor), s.NoShrink(true))

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(label).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Medium),
				s.TextColor(labelColor),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if sub != "" {
				ui.Text(sub).Style(
					s.FontSize(10.5),
					s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			}
		})

		if badge != "" {
			ui.Box().Style(
				s.Padding(1, 6),
				s.Radius(999),
				s.Background(st.pillBg()),
				s.NoShrink(true),
			).Children(func() {
				ui.Text(badge).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
			})
		}

		if dot != s.Transparent {
			ui.Box().Style(s.Size(6), s.Radius(999), s.Background(dot), s.NoShrink(true))
		}
	})
}

func (st *State) settingsPageTitle() string {
	t := st.T()
	switch st.SettingsTab {
	case SettingsWriting:
		return t.Writing
	case SettingsVocabulary:
		return t.CustomVocabulary
	case SettingsModel:
		return t.Model
	case SettingsGeneral:
		return t.General
	case SettingsAbout:
		return t.About
	default:
		return t.Settings
	}
}

func (st *State) settingsContent() {
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Padding(12, 14, 14, 14),
		s.Gap(10),
	).Children(func() {
		st.headerView(nil, st.settingsPageTitle(), nil)

		if st.FormError != "" {
			noteView(st.FormError, true)
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxHeight(panelMaxH-64),
			s.Overflow(s.Scroll),
			s.Gap(10),
		).Children(func() {
			switch st.SettingsTab {
			case SettingsWriting:
				st.writingSettingsPane()
			case SettingsVocabulary:
				st.vocabularySettingsPane()
			case SettingsModel:
				st.modelSettingsPane()
			case SettingsGeneral:
				st.generalSettingsPane()
			case SettingsAbout:
				st.aboutSettingsPane()
			}
		})
	})
}

func (st *State) writingSettingsPane() {
	t := st.T()
	settingsGroup(func() {
		switchRow(t.FixRephrase, t.FixRephraseHint, st.FixRephraseSig, st.ToggleFixRephrase)
		dividerView()
		switchRow(t.Underline, t.UnderlineHint, st.UnderlineSig, st.ToggleUnderlines)
		dividerView()
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(9, 12),
			s.Gap(12),
			s.Align(s.Center),
		).Children(func() {
			ui.Column().Style(s.Width(settingsLabelW), s.NoShrink(true), s.Gap(1)).Children(func() {
				ui.Text(t.ExtraRules).Style(s.FontSize(13))
				ui.Text(t.Optional).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Grow(1), s.Align(s.Center)).Children(func() {
				inp := ui.TextInput(st.FixInstructionsSig).
					Placeholder(t.ExtraRulesExample).
					OnChange(func() { st.FixInstructionsEdited() })
				inp.Style(s.Width(s.Fill))
			})
		})
	})

	vocabPreview := t.VocabEmpty
	if n := len(st.Settings.CustomVocabulary); n > 0 {
		shown := min(n, 4)
		vocabPreview = strings.Join(st.Settings.CustomVocabulary[:shown], ", ")
		if n > shown {
			vocabPreview += " " + i18n.Fill(t.MoreWords, n-shown)
		}
	}

	settingsGroup(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Gap(10),
			s.Radius(10),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		).OnClick(func() {
			st.SelectSettingsTab(SettingsVocabulary)
		}).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(t.CustomVocabulary).Style(s.FontSize(13))
				ui.Text(vocabPreview).Style(
					s.FontSize(11.5),
					s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
			ui.Box().Style(
				s.Padding(1, 7),
				s.Radius(999),
				s.Background(st.pillBg()),
				s.NoShrink(true),
			).Children(func() {
				ui.Text(strconv.Itoa(len(st.Settings.CustomVocabulary))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			ui.Icon(iconChevRt).Style(s.Size(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		})
	})
}

func (st *State) vocabularySettingsPane() {
	t := st.T()
	settingsGroup(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			ui.Text(t.VocabHint).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))

			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				inp := ui.TextInput(st.VocabInputSig).
					Placeholder(t.VocabPlaceholder).
					OnSubmit(func() { st.AddVocabulary() })
				inp.Style(s.Grow(1))
				ui.PrimaryButton(t.Add).
					Style(s.Radius(8), s.Padding(5, 12)).
					OnClick(func() { st.AddVocabulary() })
			})

			if len(st.Settings.CustomVocabulary) > 6 || st.VocabFilterSig.Peek() != "" {
				inp := ui.TextInput(st.VocabFilterSig).
					Placeholder(t.VocabFilter)
				inp.Style(s.Width(s.Fill))
			}

			ui.Dynamic(func() {
				filter := strings.ToLower(strings.TrimSpace(st.VocabFilterSig.Get()))
				words := st.Settings.CustomVocabulary
				if filter != "" {
					var filtered []string
					for _, w := range words {
						if strings.Contains(strings.ToLower(w), filter) {
							filtered = append(filtered, w)
						}
					}
					words = filtered
				}

				if len(words) == 0 {
					msg := t.VocabEmpty
					if len(st.Settings.CustomVocabulary) > 0 {
						msg = t.VocabNoMatches
					}
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.PaddingY(4))
					return
				}

				ui.Column().Style(
					s.Width(s.Fill),
					s.MaxHeight(220),
					s.Overflow(s.Scroll),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Gap(6),
					).Children(func() {
						for _, word := range words {
							st.vocabChip(word)
						}
					})
				})
			})
		})
	})
}

func (st *State) vocabChip(word string) {
	t := st.T()
	ui.Row().Style(
		s.Padding(3, 5, 3, 10),
		s.Gap(4),
		s.Align(s.Center),
		s.Radius(999),
		s.Background(st.pillBg()),
		border(1, s.Palette.Border),
	).Children(func() {
		ui.Text(word).Style(s.FontSize(12))
		ui.Button("").
			Label(i18n.Fill(t.RemoveWord, word)).
			Style(
				s.Size(16),
				s.Padding(0),
				s.Radius(999),
				s.Background(s.Transparent),
				border(0, s.Transparent),
				s.Justify(s.Center),
				s.Align(s.Center),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).
			OnClick(func() { st.RemoveVocabulary(word) }).
			Children(func() {
				ui.Icon(iconClose).Style(s.Size(10), s.TextColor(s.Palette.TextMuted))
			})
	})
}

func (st *State) modelSettingsPane() {
	t := st.T()
	settingsGroup(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			seg := ui.Segmented(st.ProviderIdx, t.OnDevice, t.ChatGPTPlan, "API").FillEqually()
			seg.Style(s.Width(s.Fill))
			onSignalChange(st.ProviderIdx.Get, func(idx int) {
				if idx >= 0 && idx < len(settings.AllProviders) {
					st.SetProvider(settings.AllProviders[idx])
				}
			})
			switch st.Settings.Provider {
			case settings.ProviderOnDevice:
				st.onDeviceStatusView()
			case settings.ProviderChatGPT:
				st.chatGPTStatusView()
			}
		})

		if st.Settings.Provider == settings.ProviderAPI {
			dividerView()
			wideRow(t.APIURL, func() {
				inp := ui.TextInput(st.APIBaseSig).
					Placeholder(settings.DefaultAPIBase).
					OnChange(func() { st.APIEdited() })
				inp.Style(s.Width(s.Fill))
			})
			dividerView()
			wideRow(t.APIKey, func() {
				inp := ui.TextInput(st.APIKeySig).
					Password(true).
					Placeholder(t.APIKeyPlaceholder).
					OnChange(func() { st.APIEdited() })
				inp.Style(s.Width(s.Fill))
			})
		}

		if curModel, needsModel := st.Settings.Model(); needsModel {
			if _, miss := llm.BackendOf(st.Settings, st.OnDevice); miss.Kind == llm.MissingNone {
				dividerView()
				st.modelRow(curModel)
			}
		}

		if st.Settings.Provider != settings.ProviderOnDevice {
			dividerView()
			switchRow(t.Reasoning, t.ReasoningHint, st.ReasoningSig, st.SetReasoning)
		}
	})
}

func (st *State) generalSettingsPane() {
	t := st.T()
	settingsGroup(func() {
		wideRow(t.Appearance, func() {
			seg := ui.Segmented(st.AppearanceIdx, t.Appearances[0], t.Appearances[1], t.Appearances[2]).FillEqually()
			seg.Style(s.Width(s.Fill))
			onSignalChange(st.AppearanceIdx.Get, func(idx int) {
				if idx >= 0 && idx < len(settings.AllAppearances) {
					st.SetAppearance(settings.AllAppearances[idx])
				}
			})
		})
		dividerView()
		wideRow(t.AppLanguage, func() {
			st.appLanguageControl()
		})
		dividerView()
		wideRow(t.Shortcut, func() {
			rec := ui.ShortcutRecorder(st.ShortcutSig).
				Label(t.OpenFettle).
				OnRecording(func(r bool) {
					st.shortcutRecording = r
				})
			rec.Style(s.Width(s.Fill))
			onSignalChange(st.ShortcutSig.Get, func(sc ui.KeyShortcut) {
				if !st.syncingForm {
					st.ChangeShortcut(sc)
				}
			})
		})
		dividerView()
		switchRow(t.StartAtLogin, "", st.AtLoginSig, st.ToggleAtLogin)
		dividerView()
		switchRow(t.MenuBar, "", st.MenuBarSig, st.ToggleMenuBar)
		dividerView()
		compactRow(t.Accessibility, "", func() {
			st.accessibilityControl()
		})
	})
}

func (st *State) aboutSettingsPane() {
	t := st.T()
	settingsGroup(func() {
		st.aboutRow()
		dividerView()
		compactRow(t.SoftwareUpdates, "", st.updateControl)
		if st.Update.Kind == UpdateFailed && st.Update.Err != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 10, 12)).Children(func() {
				noteView(st.Update.Err, true)
			})
		}
	})
	settingsGroup(func() {
		compactRow(t.Author, "", func() {
			linkText(authorName, authorURL, t.BuyCoffee)
		})
		dividerView()
		compactRow(t.License, "", func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				linkText(t.MITLicense, licenseURL, "")
				ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				linkText(t.Notices, noticesURL, "")
			})
		})
		dividerView()
		compactRow(t.SourceCode, "", func() {
			linkText("GitHub", repoURL, "")
		})
	})
}

func linkText(label, url, tip string) {
	el := ui.Text(label).Style(
		s.FontSize(12.5),
		s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Text)),
	).OnClick(func() { native.OpenURL(url) })
	if tip != "" {
		el.Tooltip(tip)
	}
}

func settingsGroup(content func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Background(s.Palette.Surface),
		border(1, s.Palette.Border),
	).Children(content)
}

func wideRow(label string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(9, 12),
		s.Gap(12),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.Width(settingsLabelW), s.NoShrink(true), s.FontSize(13))
		ui.Row().Style(s.Grow(1), s.Align(s.Center)).Children(control)
	})
}

func switchRow(label, hint string, value *ui.Signal[bool], onChange func(bool)) {
	compactRow(label, hint, func() {
		ui.Switch(value, "").Label(label).OnChange(func() {
			onChange(value.Peek())
		})
	})
}

func compactRow(label, hint string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(9, 12),
		s.Gap(12),
		s.Align(s.Center),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(label).Style(s.FontSize(13))
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})
		control()
	})
}

func (st *State) appLanguageControl() {
	t := st.T()
	options := make([]string, 0, len(i18n.All)+1)
	options = append(options, t.SystemLanguage)
	for _, l := range i18n.All {
		options = append(options, l.NativeName())
	}
	cur := t.SystemLanguage
	if st.Settings.AppLanguage != nil {
		cur = i18n.Locale(*st.Settings.AppLanguage).NativeName()
	}
	sig := ui.NewSignal(cur)
	ui.Select(sig, options).Label(t.AppLanguage).Style(s.Width(s.Fill))
	onSignalChange(sig.Get, func(v string) {
		if v != cur {
			st.PickAppLanguage(v)
		}
	})
}

func (st *State) modelRow(curModel string) {
	t := st.T()
	wideRow(t.Model, func() {
		if st.Models.Kind == ModelsLoading {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.FontSize(11))
				ui.Text(t.LoadingModels).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		if st.Models.Kind == ModelsReady && len(st.Models.List) > 0 {
			sig := ui.NewSignal(curModel)
			ui.Select(sig, st.Models.List).Label(t.Model).Style(s.Width(s.Fill))
			onSignalChange(sig.Get, func(v string) {
				if v != "" && v != curModel {
					st.PickModel(v)
				}
			})
			return
		}
		sig := ui.NewSignal(curModel)
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			inp := ui.TextInput(sig).Placeholder(t.ChooseModel).OnChange(func() {
				st.PickModel(sig.Peek())
			})
			inp.Style(s.Grow(1))
			ui.Button(t.TryAgain).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.LoadModels() })
		})
	})
	if st.Models.Kind == ModelsFailed && st.Models.Err != "" {
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			noteView(st.Models.Err, true)
		})
	}
}

func (st *State) onDeviceStatusView() {
	t := st.T()
	if st.OnDeviceStat == llm.AvailabilityReady {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(iconCheck).Style(s.Size(14), s.TextColor(s.Hex("#22c55e")))
			ui.Text(t.OnDeviceReady).Style(s.FontSize(12.5), s.Grow(1))
		})
		return
	}
	fixable := st.OnDeviceStat == llm.AvailabilityTurnedOff || st.OnDeviceStat == llm.AvailabilityNotReady
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		noteView(onDeviceStatusMsg(t, st.OnDeviceStat), !fixable)
		if fixable {
			ui.Button(t.OpenSystemSettings).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() {
				st.OpenAppleIntelligence()
			})
		}
	})
}

func (st *State) chatGPTStatusView() {
	t := st.T()
	if st.Login.Kind == LoginWaiting {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(t.FinishSignIn).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Button(t.Cancel).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.CancelSignIn() })
		})
		return
	}
	if auth := st.Settings.Credentials.ChatGPT; auth != nil {
		who := t.ChatGPTUser
		if auth.Email != nil && *auth.Email != "" {
			who = *auth.Email
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(iconCheck).Style(s.Size(14), s.TextColor(s.Hex("#22c55e")))
			ui.Text(i18n.Fill(t.SignedInAs, who)).Style(s.FontSize(12.5), s.Grow(1))
			ui.Button(t.SignOut).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.SignOut() })
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.PrimaryButton(t.SignIn).Style(s.Radius(14), s.Padding(5, 12)).OnClick(func() { st.SignIn() })
		if st.Login.Kind == LoginFailed && st.Login.Err != "" {
			noteView(st.Login.Err, true)
		}
	})
}

func (st *State) accessibilityControl() {
	t := st.T()
	if st.Trusted {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Icon(iconCheck).Style(s.Size(14), s.TextColor(s.Hex("#22c55e")))
			ui.Text(t.Allowed).Style(s.FontSize(12.5))
		})
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
		if st.AskedAccess {
			ui.Button(t.CheckAgain).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.RecheckAccessibility() })
		}
		ui.Button(t.Allow).Tooltip(t.AllowHelp).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.AllowAccessibility() })
	})
}

func (st *State) aboutRow() {
	t := st.T()
	ui.Row().Style(s.Width(s.Fill), s.Padding(12), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(
			s.Size(38),
			s.Radius(10),
			s.Background(st.accentSoftBg()),
			border(1, s.RGBA(21, 129, 149, 0.3)),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Icon(appIcon()).Style(s.Size(19), s.TextColor(s.Palette.Accent))
		})

		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(appinfo.Name()).Style(s.FontSize(13.5), s.FontWeight(s.Weight(600)))
			ui.Text(i18n.Fill(t.Version, appinfo.Version)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			switch st.Update.Kind {
			case UpdateLatest:
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Icon(iconCheck).Style(s.Size(12), s.TextColor(s.Hex("#22c55e")))
					ui.Text(t.UpToDate).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
				})
			case UpdateAvailable:
				ui.Text(t.UpdateHelp).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func (st *State) updateControl() {
	t := st.T()
	switch st.Update.Kind {
	case UpdateChecking, UpdateInstalling:
		status := t.Checking
		if st.Update.Kind == UpdateInstalling {
			status = i18n.Fill(t.Updating, st.Update.Version)
		}
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Spinner().Style(s.FontSize(10))
			ui.Text(status).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
		})
	case UpdateAvailable:
		label := i18n.Fill(t.UpdateTo, st.Update.Version)
		ui.PrimaryButton("").Label(label).
			Style(s.Radius(8), s.Padding(4, 10), s.Gap(5), s.Align(s.Center)).
			OnClick(st.InstallUpdate).
			Children(func() {
				ui.Icon(iconDl).Style(s.Size(12))
				ui.Text(label).Style(s.FontSize(12.5))
			})
	default:
		label := t.CheckUpdates
		if st.Update.Kind == UpdateFailed {
			label = t.TryAgain
		}
		ui.Button(label).Style(s.Radius(8), s.Padding(4, 10)).OnClick(st.CheckUpdate)
	}
}
