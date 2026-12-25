package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

var pages = []struct{ id, key, icon string }{{"overview", "overview", "dashboard"}, {"groups", "groups", "folder"}, {"connections", "connections", "swap_vert"}, {"logs", "logs", "text_snippet"}, {"tools", "tools", "terminal"}, {"settings", "settings", "settings"}, {"core", "core", "memory"}}

func pageLabel(locale, key string) string {
	m := locales.In(locale)
	switch key {
	case "overview":
		return m.Overview()
	case "groups":
		return m.Groups()
	case "connections":
		return m.Connections()
	case "logs":
		return m.Logs()
	case "tools":
		return m.Tools()
	case "settings":
		return m.Settings()
	case "core":
		return m.Core()
	default:
		return key
	}
}

func (a *App) view() {
	c := ui.Current()
	type themeKey struct {
		dark   bool
		accent string
	}
	themeField := a.settings.Field(func(s *storage.Settings) *string { return &s.Theme })
	accentField := a.settings.Field(func(s *storage.Settings) *string { return &s.Accent })
	langField := a.settings.Field(func(s *storage.Settings) *string { return &s.Language })

	ui.Watch(func() themeKey {
		dark := c.Theme().Dark
		theme := themeField.Get()
		if theme == "light" {
			dark = false
		} else if theme == "dark" {
			dark = true
		}
		return themeKey{dark: dark, accent: accentField.Get()}
	}, func(k, _ themeKey) {
		a.palette = makePalette(k.dark, k.accent)
		c.SetTheme(a.palette.theme)
	})

	size := c.Size()
	compact := ui.NewMemo(func() bool { return size.Get().Width <= compactBreakpoint })
	compactMenu := ui.NewSignal(false)
	cardDialog := ui.NewSignal(false)

	ui.DynamicOn(func() string {
		langField.Get()
		return a.language()
	}, func(_ string) {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
			ui.Show(func() bool { return !compact.Get() }, func() {
				a.sidebar(false, compactMenu)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
				a.toolbar(compact, compactMenu, cardDialog)
				ui.DynamicOn(a.page.Get, func(page string) {
					ui.Column().Key(page).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), pageTransition).Children(func() {
						switch page {
						case "overview":
							a.overview()
						case "groups":
							a.groups()
						case "connections":
							a.connections()
						case "logs":
							a.logs()
						case "tools":
							a.tools()
						case "core":
							a.coreView()
						case "settings":
							a.settingsView()
						}
					})
				})
			})
		})
		ui.Show(func() bool { return compact.Get() && compactMenu.Get() }, func() {
			ui.Overlay(func() {
				back := ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.RGBA(0, 0, 0, .3)), overlayTransition).Modal()
				back.OverlayShortcut(0, ui.KeyEscape, func() { compactMenu.Set(false) })
				back.Children(func() {
					panel := ui.Column().Style(style.Width(sidebarWidth), style.Height(style.Fill), navigationDrawerTransition()).Children(func() { a.sidebar(true, compactMenu) })
					panel.OnPressOutside(func() { compactMenu.Set(false) })
				})
			})
		})
		a.dialogs(cardDialog)
		ui.Show(a.closing.Get, func() {
			ui.Overlay(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background.Alpha(.95)), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Modal().Children(func() {
					ui.Spinner()
					ui.Text(locales.In(a.language()).ServiceStopping())
				})
			})
		})
	})
}

func (a *App) sidebar(showServerPicker bool, compactMenu *ui.Signal[bool]) {
	ui.Column().Style(
		style.Width(sidebarWidth),
		style.NoShrink(true),
		style.Height(style.Fill),
		style.Background(style.Palette.Surface),
		style.Padding(16, 12),
		style.Gap(6),
		style.BorderColor(style.Palette.Border),
		style.BorderWidth(0, 1, 0, 0),
	).Children(func() {
		ui.Column().Style(style.Padding(12, 14, 26), style.Gap(2)).Children(func() {
			ui.Text("BoxPilot").Style(style.Font("Source Serif 4, Georgia, serif"), style.FontSize(23), style.FontWeight(560))
		})
		for _, page := range pages {
			page := page
			b := ui.ButtonBase().Key(page.id).Label(pageLabel(a.language(), page.key)).Style(
				style.Width(style.Fill),
				style.Height(38),
				style.Radius(10),
				style.Padding(0, 14, 0, 14),
				style.Gap(12),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Background(func() style.Color {
					if a.page.Get() == page.id {
						return style.Palette.SurfacePressed
					}
					return style.Color{}
				}),
				style.TextColor(func() style.Color {
					if a.page.Get() == page.id {
						return style.Palette.Accent
					}
					return style.Palette.TextMuted
				}),
				interactionTransition,
			)
			b.Children(func() {
				ui.Icon(icons[page.icon]).Style(style.Width(17), style.Height(17))
				ui.Text(pageLabel(a.language(), page.key)).Style(style.FontSize(13), style.FontWeight(500), style.Grow(1))
			})
			b.OnClick(func() { a.page.Set(page.id); compactMenu.Set(false) })
		}
		ui.Spacer()
		ui.Column().Style(style.Padding(12), style.Gap(10), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			if showServerPicker {
				a.serverPicker(true)
			}
			phase := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Phase })
			version := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Version })
			ui.Row().Style(style.Gap(6)).Children(func() {
				a.pillDyn(func() string {
					return a.phaseLabelFor(phase.Get())
				}, func() style.Color {
					return a.statusColor(phase.Get())
				})
				ui.Show(func() bool {
					return version.Get() != ""
				}, func() {
					a.labelDyn(version.Get).Style(style.FontSize(10))
				})
			})
			transitionedButton(locales.In(a.language()).Quit()).Style(style.Width(style.Fill)).OnClick(mygo.App.Quit)
		})
	})
}

func (a *App) serverPickerOptions(servers []storage.Server) (choices, ids []string) {
	choices = []string{locales.In(a.language()).ThisComputer()}
	ids = []string{localID}
	for _, server := range servers {
		choices = append(choices, server.Name+" · "+server.ID[:min(6, len(server.ID))])
		ids = append(ids, server.ID)
	}
	return choices, ids
}

func (a *App) serverPicker(compact bool) {
	serversField := a.settings.Field(func(s *storage.Settings) *[]storage.Server { return &s.Servers })
	activeIDField := a.settings.Field(func(s *storage.Settings) *string { return &s.ActiveID })
	choice := ui.NewSignal("")
	ui.Watch(func() string {
		choices, ids := a.serverPickerOptions(serversField.Get())
		activeID := activeIDField.Get()
		selected := choices[0]
		for i, id := range ids {
			if id == activeID {
				selected = choices[i]
				break
			}
		}
		return selected
	}, func(v, _ string) {
		choice.Set(v)
	})
	pickerWidth := float32(200)
	if compact {
		pickerWidth = 150
	}
	ui.Select(choice, func() []string {
		choices, _ := a.serverPickerOptions(serversField.Get())
		return choices
	}).Key("active-server").Style(style.Width(pickerWidth)).Label(locales.In(a.language()).Servers()).OnChange(func() {
		selected := choice.Peek()
		choices, ids := a.serverPickerOptions(a.settings.Peek().Servers)
		for i, label := range choices {
			if label == selected {
				a.activate(ids[i])
				break
			}
		}
	})
}

func (a *App) toolbar(compact *ui.Memo[bool], compactMenu, cardDialog *ui.Signal[bool]) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Height(52),
		style.Padding(0, 20, 0, 20),
		style.Gap(12),
		style.Align(style.Center),
		style.Background(style.Palette.Background),
		style.BorderColor(style.Palette.Border),
		style.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		ui.Show(compact.Get, func() {
			a.iconButton("navigation", locales.In(a.language()).ToggleNavigation(), "☰", func() {
				compactMenu.Set(!compactMenu.Peek())
			})
		})
		ui.Text(func() string { return pageLabel(a.language(), a.page.Get()) }).Style(
			style.Font("Source Serif 4, Georgia, serif"),
			style.FontSize(20),
			style.FontWeight(560),
			style.TextColor(style.Palette.Text),
		)
		ui.Spacer()
		ui.Show(func() bool { return !compact.Get() }, func() {
			a.serverPicker(false)
		})
		activeIDField := a.settings.Field(func(s *storage.Settings) *string { return &s.ActiveID })
		actionKind := ui.NewMemo(func() string {
			activeID := activeIDField.Get()
			if activeID == localID || activeID == "" {
				a.core.rev.Get()
				if a.core.state.Phase == "running" {
					return "stop"
				}
				return "start"
			}
			return "retry"
		})
		ui.DynamicOn(actionKind.Get, func(kind string) {
			switch kind {
			case "stop":
				transitionedButton(locales.In(a.language()).Stop()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["core-start"] || a.busy["core-stop"] || a.closing.Get()
				}).OnClick(a.toggleCore)
			case "start":
				transitionedPrimaryButton(locales.In(a.language()).Start()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["core-start"] || a.busy["core-stop"] || a.closing.Get()
				}).OnClick(a.toggleCore)
			default:
				a.iconButton("reconnect", locales.In(a.language()).Retry(), "↻", func() { a.activate(a.settings.Peek().ActiveID) })
			}
		})
		ui.Show(func() bool { return a.page.Get() == "overview" }, func() {
			a.iconButton("manage-cards", locales.In(a.language()).DashboardItems(), "⚙", func() { cardDialog.Set(true) })
		})
	})
}

func (a *App) activeName() string {
	settings := a.settings.Peek()
	if settings.ActiveID == localID || settings.ActiveID == "" {
		return locales.In(a.language()).ThisComputer()
	}
	for _, s := range settings.Servers {
		if s.ID == settings.ActiveID {
			return s.Name
		}
	}
	return "BoxPilot"
}

func (a *App) phaseLabel() string {
	return a.phaseLabelFor(a.snapshot.Peek().Phase)
}

func (a *App) phaseLabelFor(phase string) string {
	switch phase {
	case "active":
		return locales.In(a.language()).Connected()
	case "connecting":
		return locales.In(a.language()).Connecting()
	case "error":
		return locales.In(a.language()).ConnectionFailed()
	}
	return locales.In(a.language()).Unavailable()
}

func (a *App) streamBanner() {
	errField := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Error })
	phaseField := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Phase })
	ui.Show(func() bool {
		return errField.Get() != ""
	}, func() {
		ui.Text(func() string {
			return a.redactSensitive(errField.Get())
		}).Style(
			style.FontSize(12),
			style.TextColor(style.Palette.Danger),
			style.Background(style.Palette.Danger.Alpha(.08)),
			style.Padding(12),
			style.Radius(10),
			style.Width(style.Fill),
		).Selectable()
	})
	ui.Show(func() bool {
		return phaseField.Get() == "connecting"
	}, func() {
		ui.Row().Style(style.Gap(10)).Children(func() {
			ui.Spinner().Style(style.Width(15), style.Height(15))
			a.label(locales.In(a.language()).Connecting())
		})
	})
}

func (a *App) pageTitle(_ string, actions func()) {
	if actions != nil {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Justify(style.End)).Children(actions)
	}
	a.streamBanner()
}

func (a *App) dialogs(cardDialog *ui.Signal[bool]) {
	c := ui.Current()
	a.serverForm()
	a.profileForm()
	a.cardManager(cardDialog)

	ui.DialogBase(a.dialog.errorOpen, func(back, panel ui.Element) {
		animateDialog(back, panel)
		back.Style(dialogBackdropStyle)
		panel.Style(
			style.Width(480),
			style.MaxWidth(style.Percent(94)),
			style.Padding(24),
			style.Radius(20),
			style.Background(colorCard),
			style.Gap(16),
		)
		ui.Text(locales.In(a.language()).Error()).Style(style.FontSize(20), style.FontWeight(style.Bold))
		ui.ScrollView().Style(style.MaxHeight(300), style.Width(style.Fill)).Children(func() {
			ui.Text(func() string {
				a.dialog.rev.Get()
				return a.dialog.errorText
			}).Selectable().Style(style.Font("monospace"), style.FontSize(12), style.Padding(0, scrollbarGutter, 0, 0))
		})
		ui.Row().Style(style.Gap(10), style.Justify(style.End)).Children(func() {
			transitionedButton(locales.In(a.language()).Copy()).OnClick(func() { c.WriteClipboard(a.dialog.errorText) })
			transitionedPrimaryButton(locales.In(a.language()).Ok()).OnClick(func() { a.dialog.errorOpen.Set(false) })
		})
	})

	ui.DialogBase(a.dialog.confirmOpen, func(back, panel ui.Element) {
		animateDialog(back, panel)
		back.Style(dialogBackdropStyle)
		panel.Style(
			style.Width(480),
			style.MaxWidth(style.Percent(94)),
			style.Padding(24),
			style.Radius(20),
			style.Background(colorCard),
			style.Gap(16),
		)
		ui.Text(func() string {
			a.dialog.rev.Get()
			return a.dialog.confirmTitle
		}).Style(style.FontSize(20), style.FontWeight(style.Bold))
		ui.Text(func() string {
			a.dialog.rev.Get()
			return a.dialog.confirmMessage
		})
		ui.Row().Style(style.Justify(style.End), style.Gap(10)).Children(func() {
			transitionedButton(locales.In(a.language()).Cancel()).OnClick(func() { a.dialog.confirmOpen.Set(false) })
			transitionedPrimaryButton(func() string {
				a.dialog.rev.Get()
				return a.confirmButtonLabel()
			}).OnClick(func() {
				action := a.dialog.confirmAction
				a.dialog.confirmOpen.Set(false)
				a.dialog.confirmAction = nil
				if action != nil {
					action()
				}
			})
		})
	})
}

func (a *App) unsupported(stream string) {
	streamErr := a.snapshot.Select(func(sn *api.Snapshot) string { return sn.StreamErrors[stream] })
	ui.Show(func() bool {
		return streamErr.Get() != ""
	}, func() {
		ui.Text(func() string {
			return stream + ": " + streamErr.Get()
		}).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Selectable()
	})
}

func includes(s []string, value string) bool {
	for _, v := range s {
		if v == value {
			return true
		}
	}
	return false
}

func remove(s []string, value string) []string {
	out := make([]string, 0, len(s))
	for _, v := range s {
		if v != value {
			out = append(out, v)
		}
	}
	return out
}

func tidy(s string) string { return strings.TrimSpace(s) }
