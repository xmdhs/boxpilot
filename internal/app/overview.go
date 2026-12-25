package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/model"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

var cardIDs = []string{"upload", "download", "status", "connections", "mode"}

func (a *App) cardTitle(id string) string {
	switch id {
	case "upload":
		return locales.In(a.language()).Upload()
	case "download":
		return locales.In(a.language()).Download()
	case "status":
		return locales.In(a.language()).Status()
	case "connections":
		return locales.In(a.language()).Connections()
	case "mode":
		return locales.In(a.language()).Mode()
	}
	return id
}

func (a *App) overview() {
	c := ui.Current()

	uptimeTick := ui.NewSignal(0)
	var cancelTick func()
	var armTick func()
	armTick = func() {
		if cancelTick != nil {
			cancelTick()
		}
		cancelTick = c.After(time.Second, func() {
			uptimeTick.Set(uptimeTick.Peek() + 1)
			armTick()
		})
	}
	startedAt := a.snapshot.Field(func(sn *api.Snapshot) *int64 { return &sn.StartedAt })
	phase := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Phase })
	version := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.Version })
	serviceStatus := a.snapshot.Select(func(sn *api.Snapshot) daemon.ServiceStatus_Type { return sn.ServiceStatus.GetStatus() })
	uploadHist := a.snapshot.Field(func(sn *api.Snapshot) *[]float64 { return &sn.UploadHistory })
	downloadHist := a.snapshot.Field(func(sn *api.Snapshot) *[]float64 { return &sn.DownloadHistory })
	uplinkRate := a.snapshot.Select(func(sn *api.Snapshot) string {
		if !sn.Status.GetTrafficAvailable() {
			return "…"
		}
		return model.FormatBytes(uint64(max(0, sn.Status.GetUplink()))) + "/s"
	})
	downlinkRate := a.snapshot.Select(func(sn *api.Snapshot) string {
		if !sn.Status.GetTrafficAvailable() {
			return "…"
		}
		return model.FormatBytes(uint64(max(0, sn.Status.GetDownlink()))) + "/s"
	})
	uplinkTotal := a.snapshot.Select(func(sn *api.Snapshot) string {
		if !sn.Status.GetTrafficAvailable() {
			return "…"
		}
		return model.FormatBytes(uint64(max(0, sn.Status.GetUplinkTotal())))
	})
	downlinkTotal := a.snapshot.Select(func(sn *api.Snapshot) string {
		if !sn.Status.GetTrafficAvailable() {
			return "…"
		}
		return model.FormatBytes(uint64(max(0, sn.Status.GetDownlinkTotal())))
	})
	memoryText := a.snapshot.Select(func(sn *api.Snapshot) string {
		return model.FormatMemory(sn.Status.GetMemory())
	})
	goroutinesText := a.snapshot.Select(func(sn *api.Snapshot) string {
		return fmt.Sprint(sn.Status.GetGoroutines())
	})
	connsInText := a.snapshot.Select(func(sn *api.Snapshot) string {
		return fmt.Sprint(sn.Status.GetConnectionsIn())
	})
	connsOutText := a.snapshot.Select(func(sn *api.Snapshot) string {
		return fmt.Sprint(sn.Status.GetConnectionsOut())
	})
	modesKey := a.snapshot.Select(func(sn *api.Snapshot) string {
		return strings.Join(sn.Modes, "\x00")
	})
	hasModes := a.snapshot.Select(func(sn *api.Snapshot) bool {
		return len(sn.Modes) > 1
	})
	currentMode := a.snapshot.Field(func(sn *api.Snapshot) *string { return &sn.CurrentMode })

	ui.Watch(func() bool {
		return startedAt.Get() > 0
	}, func(running, _ bool) {
		if running {
			armTick()
		} else if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
	})
	ui.OnCleanup(func() {
		if cancelTick != nil {
			cancelTick()
		}
	})

	serversCount := a.settings.Select(func(s *storage.Settings) int { return len(s.Servers) })
	cardsField := a.settings.Field(func(s *storage.Settings) *[]string { return &s.Cards })
	disabledCardsField := a.settings.Field(func(s *storage.Settings) *[]string { return &s.DisabledCards })

	ui.Show(func() bool {
		a.core.rev.Get()
		return (serversCount.Get() == 0 && len(a.core.profiles) == 0) || !a.connected.Get()
	}, func() {
		pageScroll(pageGap, true, func() {
			a.pageTitle(locales.In(a.language()).Overview(), nil)
			a.overviewProfile()
		})
	}, func() {
		pageScroll(18, true, func() {
			a.pageTitle(locales.In(a.language()).Overview(), nil)
			ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
				a.pillDyn(func() string {
					switch serviceStatus.Get() {
					case daemon.ServiceStatus_STARTING:
						return locales.In(a.language()).ServiceStarting()
					case daemon.ServiceStatus_STARTED:
						return locales.In(a.language()).ServiceIsRunning()
					case daemon.ServiceStatus_STOPPING:
						return locales.In(a.language()).ServiceStopping()
					case daemon.ServiceStatus_FATAL:
						return locales.In(a.language()).ServiceFailedToStart()
					default:
						return locales.In(a.language()).ServiceNotStarted()
					}
				}, func() style.Color {
					return a.statusColor(phase.Get())
				})
				ui.Show(func() bool {
					return startedAt.Get() > 0
				}, func() {
					a.labelDyn(func() string {
						uptimeTick.Get()
						s := startedAt.Get()
						if s <= 0 {
							return ""
						}
						return locales.In(a.language()).Uptime() + " " + model.FormatDuration(time.Since(time.UnixMilli(s)))
					})
				})
				ui.Spacer()
				a.labelDyn(version.Get)
			})

			ui.Row().Key("overview-cards").Style(style.Wrap(true), style.Align(style.Stretch), style.Gap(16), style.Width(style.Fill)).Children(func() {
				ui.Dynamic(func() {
					order := cardsField.Get()
					disabled := disabledCardsField.Get()
					if len(order) == 0 {
						order = cardIDs
					}
					for _, id := range order {
						id := id
						if !includes(cardIDs, id) || includes(disabled, id) {
							continue
						}
						renderCard := func() {
							card := a.card(a.cardTitle(id), func() {
								switch id {
								case "upload":
									ui.Text(uplinkRate.Get).Style(style.Font("monospace"), style.FontSize(25), style.FontWeight(500))
									a.labelDyn(uplinkTotal.Get).Style(style.Font("monospace"))
									a.sparkline(uploadHist)
								case "download":
									ui.Text(downlinkRate.Get).Style(style.Font("monospace"), style.FontSize(25), style.FontWeight(500))
									a.labelDyn(downlinkTotal.Get).Style(style.Font("monospace"))
									a.sparkline(downloadHist)
								case "status":
									a.lineDyn(locales.In(a.language()).Memory(), memoryText.Get)
									a.lineDyn("Goroutines", goroutinesText.Get)
								case "connections":
									a.lineDyn(locales.In(a.language()).Inbound(), connsInText.Get)
									a.lineDyn(locales.In(a.language()).Outbound(), connsOutText.Get)
								case "mode":
									ui.DynamicOn(modesKey.Get, func(_ string) {
										modes := append([]string(nil), a.snapshot.Peek().Modes...)
										if len(modes) > 1 && len(modes) <= 3 {
											indexOf := func(current string) int {
												for i, mode := range modes {
													if mode == current {
														return i
													}
												}
												return 0
											}
											selected := ui.NewSignal(indexOf(currentMode.Peek()))
											ui.Watch(func() int {
												return indexOf(currentMode.Get())
											}, func(v, _ int) { selected.Set(v) })
											ui.Segmented(selected, modes...).FillEqually().Key("mode-segmented").Style(style.Width(style.Fill)).Label(locales.In(a.language()).ClashMode()).OnChange(func() {
												idx := selected.Peek()
												if idx >= 0 && idx < len(modes) {
													next := modes[idx]
													a.rpc("mode", func(ctx context.Context, client *api.Client) error { return client.SetClashMode(ctx, next) })
												}
											})
										} else if len(modes) > 3 {
											mode := ui.NewSignal(currentMode.Peek())
											ui.Watch(currentMode.Get, func(v, _ string) { mode.Set(v) })
											ui.Select(mode, modes).Key("mode-select").Style(style.Width(style.Fill)).Label(locales.In(a.language()).ClashMode()).OnChange(func() {
												next := mode.Peek()
												a.rpc("mode", func(ctx context.Context, client *api.Client) error { return client.SetClashMode(ctx, next) })
											})
										}
									})
								}
							})
							basis := style.Basis(overviewCardWidth)
							if id == "mode" {
								basis = style.Basis(style.Percent(100))
							}
							card.Key("card-"+id).Label(locales.In(a.language()).DashboardCard()+": "+a.cardTitle(id)).Style(basis, style.Grow(1), style.MinWidth(0))
						}
						if id == "mode" {
							ui.Show(hasModes.Get, renderCard)
						} else {
							renderCard()
						}
					}
				})
			})

			a.overviewProfile()
			a.unsupported("status")
			a.unsupported("clashMode")
		})
	})
}

func (a *App) overviewProfile() {
	activeIDField := a.settings.Field(func(s *storage.Settings) *string { return &s.ActiveID })
	ui.Show(func() bool {
		id := activeIDField.Get()
		return id == localID || id == ""
	}, func() {
		profilesMemo := ui.NewMemoFunc(func() []core.Profile {
			a.core.rev.Get()
			return slices.Clone(a.core.profiles)
		}, func(a, b []core.Profile) bool {
			return slices.EqualFunc(a, b, func(x, y core.Profile) bool {
				return x.ID == y.ID &&
					x.Name == y.Name &&
					x.Path == y.Path &&
					x.Type == y.Type &&
					x.RemoteURL == y.RemoteURL &&
					x.AutoUpdate == y.AutoUpdate &&
					x.AutoUpdateInterval == y.AutoUpdateInterval &&
					x.LastUpdated.Equal(y.LastUpdated)
			})
		})
		a.card(locales.In(a.language()).Profiles(), func() {
			ui.Show(func() bool { return len(profilesMemo.Get()) == 0 }, func() {
				a.label(locales.In(a.language()).NoProfilesYetCreateImportOrAddARemoteProfile())
			})
			ui.For(profilesMemo, func(p core.Profile) string { return p.ID }, func(profile core.Profile) {
				a.profileRow(profile)
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Wrap(true)).Children(func() {
				transitionedButton(locales.In(a.language()).NewProfile()).OnClick(func() {
					d := newProfileDraft("local")
					d.name.Set(locales.In(a.language()).NewProfile())
					d.content.Set(core.DefaultConfig())
					a.openProfileDraft(d)
				})
				transitionedButton(locales.In(a.language()).Remote()).OnClick(func() { a.newRemoteProfile("", "") })
				transitionedButton(locales.In(a.language()).ImportFromFile()).OnClick(a.importProfile)
			})
		})
	})
}

func (a *App) cardManager(open *ui.Signal[bool]) {
	ui.DialogBase(open, func(back, panel ui.Element) {
		animateDialog(back, panel)
		back.Style(dialogBackdropStyle)
		panel.Style(
			style.Width(480),
			style.MaxWidth(style.Percent(94)),
			style.Padding(24),
			style.Radius(20),
			style.Background(colorCard),
			style.Gap(14),
		)
		ui.Text(locales.In(a.language()).DashboardItems()).Style(style.FontSize(20), style.FontWeight(style.Bold))
		cardsField := a.settings.Field(func(s *storage.Settings) *[]string { return &s.Cards })
		disabledCardsField := a.settings.Field(func(s *storage.Settings) *[]string { return &s.DisabledCards })
		orderMemo := ui.NewMemoFunc(func() []string {
			raw := cardsField.Get()
			if len(raw) == 0 {
				raw = cardIDs
			}
			out := make([]string, 0, len(raw))
			for _, id := range raw {
				if includes(cardIDs, id) {
					out = append(out, id)
				}
			}
			return out
		}, func(a, b []string) bool {
			return slices.Equal(a, b)
		})
		ui.For(orderMemo, func(id string) string { return id }, func(id string) {
			idx := ui.NewMemo(func() int { return slices.Index(orderMemo.Get(), id) })
			move := func(delta int) {
				cur := orderMemo.Peek()
				i := slices.Index(cur, id)
				j := i + delta
				if i < 0 || j < 0 || j >= len(cur) {
					return
				}
				next := append([]string(nil), cur...)
				next[i], next[j] = next[j], next[i]
				a.settings.Update(func(s *storage.Settings) { s.Cards = next })
				a.saveSettings()
			}
			on := ui.NewSignal(!includes(disabledCardsField.Peek(), id))
			ui.Watch(func() bool {
				return !includes(disabledCardsField.Get(), id)
			}, func(v, _ bool) { on.Set(v) })
			ui.Row().Key(id).Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(a.cardTitle(id)).Style(style.Grow(1))
				a.iconButtonDisabledFn("up-"+id, "↑", "↑", func() bool {
					return idx.Get() <= 0
				}, func() { move(-1) })
				a.iconButtonDisabledFn("down-"+id, "↓", "↓", func() bool {
					i := idx.Get()
					return i < 0 || i >= len(orderMemo.Get())-1
				}, func() { move(1) })
				transitionedSwitch(on, "").Key("enabled-" + id).Label(a.cardTitle(id)).OnChange(func() {
					enabled := on.Peek()
					a.settings.Update(func(s *storage.Settings) {
						if enabled {
							s.DisabledCards = remove(s.DisabledCards, id)
						} else {
							s.DisabledCards = append(append([]string(nil), s.DisabledCards...), id)
						}
					})
					a.saveSettings()
				})
			})
		})
		ui.Row().Style(style.Gap(10), style.Width(style.Fill)).Children(func() {
			transitionedButton(locales.In(a.language()).Reset()).OnClick(func() {
				a.settings.Update(func(s *storage.Settings) {
					s.Cards = append([]string(nil), cardIDs...)
					s.DisabledCards = nil
				})
				a.saveSettings()
			})
			ui.Spacer()
			transitionedPrimaryButton(locales.In(a.language()).Done()).OnClick(func() { open.Set(false) })
		})
	})
}
