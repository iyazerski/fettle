package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/iyazerski/fettle/internal/appinfo"
	"github.com/iyazerski/fettle/internal/i18n"
	"github.com/iyazerski/fettle/internal/settings"
)

var allSteps = [4]OnboardingStep{StepWelcome, StepModel, StepAccess, StepDone}

func (st *State) onboardingView() {
	step := st.Step
	t := st.T()

	lead := func() {
		if step == StepWelcome {
			ic := iconSparkle
			if appinfo.Dev {
				ic = iconHammer
			}
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
		} else {
			iconBtn(iconBack, t.Back, false, func() { st.OnboardingBack() })
		}
	}
	dots := func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MarginRight(4)).Children(func() {
			for _, at := range allSteps {
				col := s.Palette.Border
				if at <= step {
					col = s.Palette.Accent
				}
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col))
			}
		})
	}

	st.headerView(lead, appinfo.Name(), dots)

	shortcutStr := st.Settings.Shortcut
	if parsed, err := ui.ParseKeyShortcut(shortcutStr); err == nil && !parsed.IsZero() {
		shortcutStr = parsed.String()
	}

	switch step {
	case StepWelcome:
		onboardingPage(t.WelcomeTitle, i18n.Fill(t.WelcomeBody, shortcutStr), nil, func() {
			ui.PrimaryButton(t.GetStarted).Style(s.Radius(14), s.Padding(6, 14)).OnClick(func() { st.OnboardingNext() })
		})
	case StepModel:
		onboardingPage(t.ModelTitle, "", func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				st.providerChoice(settings.ProviderOnDevice, t.OnDevice, t.OnDeviceBody)
				st.providerChoice(settings.ProviderChatGPT, t.ChatGPTPlan, t.ChatGPTBody)
				st.providerChoice(settings.ProviderAPI, t.CompatibleAPI, t.APIBody)
			})
		}, func() {
			ui.PrimaryButton(t.Next).Style(s.Radius(14), s.Padding(6, 14)).OnClick(func() { st.OnboardingNext() })
		})
	case StepAccess:
		onboardingPage(t.AccessTitle, t.AccessBody, func() {
			st.accessibilityControl()
		}, func() {
			ui.PrimaryButton(t.Next).Style(s.Radius(14), s.Padding(6, 14)).OnClick(func() { st.OnboardingNext() })
		})
	case StepDone:
		onboardingPage(t.DoneTitle, i18n.Fill(t.DoneBody, shortcutStr), nil, func() {
			ui.Button(t.TryIt).Style(s.Radius(14), s.Padding(6, 14)).OnClick(func() { st.TrySample() })
			ui.PrimaryButton(t.Done).Style(s.Radius(14), s.Padding(6, 14)).OnClick(func() { st.FinishOnboarding() })
		})
	}
}

func onboardingPage(title, body string, content func(), buttons func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Weight(600)))
		if body != "" {
			ui.Text(body).Style(s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted))
		}
		if content != nil {
			ui.Column().Style(s.Width(s.Fill), s.PaddingTop(6)).Children(content)
		}
		ui.Row().Style(s.Width(s.Fill), s.PaddingTop(10), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer()
			if buttons != nil {
				buttons()
			}
		})
	})
}

func (st *State) providerChoice(p settings.Provider, title, body string) {
	picked := st.Settings.Provider == p
	edge := s.Palette.Border
	fill := s.Palette.Surface
	if picked {
		edge = s.Palette.Accent
		fill = s.RGBA(139, 92, 246, 0.09)
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12),
		s.Gap(4),
		s.Radius(10),
		border(1, edge),
		s.Background(fill),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		st.SetProvider(p)
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Medium))
			ui.Spacer()
			if picked {
				ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
			}
		})
		ui.Text(body).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		if picked {
			switch p {
			case settings.ProviderOnDevice:
				ui.Column().Style(s.Width(s.Fill), s.PaddingTop(6)).Children(func() { st.onDeviceStatusView() })
			case settings.ProviderChatGPT:
				ui.Column().Style(s.Width(s.Fill), s.PaddingTop(6)).Children(func() { st.chatGPTStatusView() })
			}
		}
	})
}
