package ui

import (
	"fmt"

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

	settingsLabelW = 136
)

// onSignalChange invokes fn only when read() changes after initial mount.
func onSignalChange[T comparable](read func() T, fn func(T)) {
	mounted := false
	ui.Watch(read, func(v, prev T) {
		if !mounted {
			mounted = true
			return
		}
		if v != prev {
			fn(v)
		}
	})
}

func (st *State) settingsView() {
	t := st.T()
	st.headerView(
		func() { iconBtn(iconBack, t.Back, false, func() { st.Back() }) },
		t.Settings,
		nil,
	)

	if st.FormError != "" {
		noteView(st.FormError, true)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.MaxHeight(panelMaxH-80),
		s.Overflow(s.Scroll),
		s.Gap(8),
	).Children(func() {
		sectionHeader(t.Model)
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
				compactRow(t.Reasoning, t.ReasoningHint, func() {
					ui.Switch(st.ReasoningSig, "").OnClick(func() {
						st.SetReasoning(st.ReasoningSig.Peek())
					})
				})
			}
		})

		sectionHeader(t.General)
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
			compactRow(t.StartAtLogin, "", func() {
				ui.Switch(st.AtLoginSig, "").OnClick(func() {
					st.ToggleAtLogin(st.AtLoginSig.Peek())
				})
			})
			dividerView()
			compactRow(t.MenuBar, "", func() {
				ui.Switch(st.MenuBarSig, "").OnClick(func() {
					st.ToggleMenuBar(st.MenuBarSig.Peek())
				})
			})
			dividerView()
			compactRow(t.Underline, t.UnderlineHint, func() {
				ui.Switch(st.UnderlineSig, "").OnClick(func() {
					st.ToggleUnderlines(st.UnderlineSig.Peek())
				})
			})
			dividerView()
			compactRow(t.Accessibility, "", func() {
				st.accessibilityControl()
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.PaddingTop(4)).Children(func() {
			settingsGroup(func() {
				st.aboutRow()
			})
		})

		st.creditsRow()
	})
}

func sectionHeader(label string) {
	ui.Text(label).Style(
		s.FontSize(11.5),
		s.FontWeight(s.Weight(600)),
		s.TextColor(s.Palette.TextMuted),
		s.PaddingLeft(4),
		s.PaddingTop(4),
	)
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
		ui.Text(label).Style(s.Width(settingsLabelW), s.FontSize(13))
		ui.Row().Style(s.Grow(1), s.Align(s.Center)).Children(control)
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
			ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#22c55e")))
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
			ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#22c55e")))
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
			ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#22c55e")))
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
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(fmt.Sprintf("%s %s", appinfo.Name(), appinfo.Version)).Style(s.FontSize(13), s.FontWeight(s.Medium))
				switch st.Update.Kind {
				case UpdateChecking:
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Spinner().Style(s.FontSize(10))
						ui.Text(t.Checking).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
				case UpdateLatest:
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(s.Hex("#22c55e")))
						ui.Text(t.UpToDate).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
				case UpdateInstalling:
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Spinner().Style(s.FontSize(10))
						ui.Text(i18n.Fill(t.Updating, st.Update.Version)).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
					})
				}
			})

			switch st.Update.Kind {
			case UpdateIdle, UpdateFailed, UpdateLatest:
				ui.Button(t.CheckUpdates).Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.CheckUpdate() })
			case UpdateAvailable:
				ui.PrimaryButton("").
					Tooltip(t.UpdateHelp).
					Style(s.Radius(14), s.Padding(4, 10), s.Gap(5), s.Align(s.Center)).
					OnClick(func() { st.InstallUpdate() }).
					Children(func() {
						ui.Icon(iconDl).Style(s.Width(12), s.Height(12))
						ui.Text(i18n.Fill(t.UpdateTo, st.Update.Version)).Style(s.FontSize(12.5))
					})
			}

			ui.Button(t.Quit).Tooltip("⌘Q").Style(s.Radius(8), s.Padding(4, 10)).OnClick(func() { st.quitApp() })
		})

		if st.Update.Kind == UpdateFailed && st.Update.Err != "" {
			noteView(st.Update.Err, true)
		}
	})
}

func (st *State) creditsRow() {
	t := st.T()
	faint := func(txt string) {
		ui.Text(txt).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
	}
	link := func(txt, url, tip string) {
		el := ui.Text(txt).Style(
			s.FontSize(11.5),
			s.TextColor(s.Palette.TextMuted),
			s.Cursor(s.CursorPointer),
			s.Hover(s.TextColor(s.Palette.Text)),
		).OnClick(func() { native.OpenURL(url) })
		if tip != "" {
			el.Tooltip(tip)
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Align(s.Center), s.Gap(5), s.PaddingTop(4)).Children(func() {
		faint(t.MadeBy)
		link(authorName, authorURL, t.BuyCoffee)
		faint("·")
		link(t.MITLicense, licenseURL, "")
		faint("·")
		link(t.Notices, noticesURL, "")
		faint("·")
		link("GitHub", repoURL, "")
	})
}
