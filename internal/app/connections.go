package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/model"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) connections() {
	detailID := ui.NewSignal("")
	ui.Watch(a.connected.Get, func(ok, _ bool) {
		if !ok {
			detailID.Set("")
		}
	})
	filterField := a.settings.Field(func(st *storage.Settings) *string { return &st.ConnectionFilter })
	sortField := a.settings.Field(func(st *storage.Settings) *string { return &st.ConnectionSort })

	filterValues := []string{"active", "closed", "all"}
	filterOptions := []string{locales.In(a.language()).Active(), locales.In(a.language()).Closed(), locales.In(a.language()).All()}
	filterOption := ui.NewSignal(filterOptions[0])
	ui.Watch(func() string {
		filter := filterField.Get()
		if filter == "" {
			filter = "active"
		}
		for i, value := range filterValues {
			if filter == value {
				return filterOptions[i]
			}
		}
		return filterOptions[0]
	}, func(v, _ string) {
		filterOption.Set(v)
	})

	sortValues := []string{"date", "traffic", "trafficTotal"}
	sortOptions := []string{locales.In(a.language()).ByDate(), locales.In(a.language()).ByTraffic(), locales.In(a.language()).ByTrafficTotal()}
	sortOption := ui.NewSignal(sortOptions[0])
	ui.Watch(func() string {
		sort := sortField.Get()
		if sort == "" {
			sort = "date"
		}
		for i, value := range sortValues {
			if sort == value {
				return sortOptions[i]
			}
		}
		return sortOptions[0]
	}, func(v, _ string) {
		sortOption.Set(v)
	})

	narrow := ui.NewMemo(narrowPage)
	pageHeader(func() {
		a.pageTitle(locales.In(a.language()).Connections(), func() {
			transitionedButton(locales.In(a.language()).CloseAllConnections()).Disabled(func() bool {
				return !a.connected.Get()
			}).OnClick(func() {
				a.confirm(locales.In(a.language()).CloseAllConnections(), "", func() {
					a.rpc("close-all", func(ctx context.Context, client *api.Client) error { return client.CloseAllConnections(ctx) })
				})
			})
		})

		ui.Show(narrow.Get, func() {
			ui.SearchField(a.connectionQuery).Key("connection-query").Style(s.Width(s.Fill), s.MinWidth(0)).Label(locales.In(a.language()).Search())
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			ui.Show(func() bool { return !narrow.Get() }, func() {
				ui.SearchField(a.connectionQuery).Key("connection-query").Style(s.Grow(1), s.MinWidth(0)).Label(locales.In(a.language()).Search())
			})
			ui.Select(filterOption, filterOptions).Key("connection-filter").Style(s.Width(100), s.NoShrink(true)).Label(locales.In(a.language()).State()).OnChange(func() {
				selected := filterOption.Peek()
				for i, option := range filterOptions {
					if selected == option {
						val := filterValues[i]
						a.settings.Update(func(st *storage.Settings) { st.ConnectionFilter = val })
						a.saveSettings()
						break
					}
				}
			})
			ui.Select(sortOption, sortOptions).Key("connection-sort").Style(s.Width(125), s.NoShrink(true)).Label(locales.In(a.language()).SortBy()).OnChange(func() {
				selected := sortOption.Peek()
				for i, option := range sortOptions {
					if selected == option {
						val := sortValues[i]
						a.settings.Update(func(st *storage.Settings) { st.ConnectionSort = val })
						a.saveSettings()
						break
					}
				}
			})
		})

		a.unsupported("connections")
	})

	connsField := a.snapshot.Field(func(sn *api.Snapshot) *[]model.ConnectionRow { return &sn.Connections })
	rows := ui.NewMemoFunc(func() []model.ConnectionRow {
		return model.FilterConnections(connsField.Get(), a.connectionQuery.Get(), filterField.Get(), sortField.Get())
	}, nil)

	ui.List(rows, func(row model.ConnectionRow) string {
		return row.Connection.GetId()
	}, func(row model.ConnectionRow, _ ui.ListRow) {
		conn := row.Connection
		b := ui.ButtonBase().Key(conn.GetId()).Label(conn.GetId()).Style(
			s.Width(s.Fill),
			s.Padding(15),
			s.Radius(12),
			s.Background(colorCard),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			interactionTransition,
		)
		b.Children(func() {
			ui.Column().Style(s.Gap(9), s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					a.pill(strings.ToUpper(conn.GetNetwork()), s.Palette.TextMuted)
					dest := conn.GetDomain()
					if dest == "" {
						dest = conn.GetDestination()
					}
					ui.Text(dest).Style(s.Grow(1), s.SingleLine(true), s.Font("monospace"), s.FontSize(12))
					if row.ClosedAt == 0 {
						a.pill(locales.In(a.language()).Active(), s.Palette.Success)
					} else {
						a.pill(locales.In(a.language()).Closed(), s.Palette.Danger)
					}
				})
				ui.Row().Style(s.Gap(20)).Children(func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Grow(1)).Children(func() {
						ui.Icon(icons["upload"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(model.FormatBytes(row.UplinkRate)+"/s").Style(s.Font("monospace"), s.FontSize(11))
						ui.Icon(icons["download"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(model.FormatBytes(row.DownlinkRate)+"/s").Style(s.Font("monospace"), s.FontSize(11))
					})
					a.label(conn.GetInboundType() + " / " + conn.GetInbound()).Style(s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(16)).Children(func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Grow(1)).Children(func() {
						ui.Icon(icons["upload"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						a.label(model.FormatBytes(row.UplinkTotal)).Style(s.Font("monospace"))
						ui.Icon(icons["download"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						a.label(model.FormatBytes(row.DownlinkTotal)).Style(s.Font("monospace"))
					})
					a.label(conn.GetOutbound()).Style(s.SingleLine(true))
				})
			})
		})
		b.OnClick(func() { detailID.Set(conn.GetId()) })
	}).KeepOffset(true).Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, pagePadding, pagePadding, pagePadding), s.Gap(8)).Key("connections-list")

	ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, pagePadding, pagePadding, pagePadding)).Children(func() {
			a.labelDyn(func() string {
				if strings.TrimSpace(a.connectionQuery.Get()) != "" {
					return locales.In(a.language()).NoMatchingConnections()
				}
				filter := filterField.Get()
				if filter == "" {
					filter = "active"
				}
				switch filter {
				case "active":
					return locales.In(a.language()).NoActiveConnections()
				case "closed":
					return locales.In(a.language()).NoClosedConnections()
				default:
					return locales.In(a.language()).NoConnections()
				}
			})
		})
	})

	ui.Show(func() bool {
		id := detailID.Get()
		if id == "" {
			return false
		}
		for _, row := range connsField.Get() {
			if row.Connection.GetId() == id {
				return true
			}
		}
		return false
	}, func() {
		a.connectionDetail(connsField, detailID)
	})
}

func (a *App) connectionDetail(connsField *ui.Store[[]model.ConnectionRow], detailID *ui.Signal[string]) {
	size := ui.Current().Size()
	ui.Overlay(func() {
		back := ui.Row().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Bottom(0), s.Left(0), s.Right(0),
			s.Justify(s.End),
			s.Background(s.RGBA(0, 0, 0, .32)),
			overlayTransition,
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, func() { detailID.Set("") })
		back.Children(func() {
			panel := ui.Column().Style(
				s.Width(func() s.Length {
					width := size.Get().Width
					if width <= compactBreakpoint {
						return s.Px(width)
					}
					return s.Px(420)
				}),
				s.Height(s.Fill),
				s.Background(s.Palette.Background),
				drawerTransition(24),
			).Role(ui.RoleDialog).Label(locales.In(a.language()).Connection())
			panel.OnPressOutside(func() { detailID.Set("") })
			panel.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(24, 24, 16, 24)).Children(func() {
					ui.Text(locales.In(a.language()).Connection()).Style(s.FontSize(22), s.FontWeight(s.Bold), s.Grow(1))
					a.iconButton("close-detail", locales.In(a.language()).Close(), "×", func() { detailID.Set("") })
				})
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Dynamic(func() {
						id := detailID.Get()
						var row model.ConnectionRow
						found := false
						for _, r := range connsField.Get() {
							if r.Connection.GetId() == id {
								row = r
								found = true
								break
							}
						}
						if !found {
							return
						}
						conn := row.Connection
						ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 24, 24, 24)).Children(func() {
							a.label(conn.GetId()).Selectable()
							a.card(locales.In(a.language()).Traffic(), func() {
								a.line(locales.In(a.language()).CreatedAt(), time.UnixMilli(conn.GetCreatedAt()).Format("2006-01-02 15:04:05"))
								a.line(locales.In(a.language()).Uplink(), model.FormatBytes(row.UplinkTotal))
								a.line(locales.In(a.language()).Downlink(), model.FormatBytes(row.DownlinkTotal))
								if row.ClosedAt > 0 {
									a.line(locales.In(a.language()).Closed(), time.UnixMilli(row.ClosedAt).Format("2006-01-02 15:04:05"))
								}
							})
							a.card(locales.In(a.language()).Metadata(), func() {
								a.line(locales.In(a.language()).Inbound(), conn.GetInbound())
								a.line(locales.In(a.language()).InboundType(), conn.GetInboundType())
								a.line(locales.In(a.language()).Network(), conn.GetNetwork())
								a.line(locales.In(a.language()).Source(), conn.GetSource())
								a.line(locales.In(a.language()).Destination(), conn.GetDestination())
								a.line(locales.In(a.language()).Domain(), conn.GetDomain())
								a.line(locales.In(a.language()).Protocol(), conn.GetProtocol())
								a.line(locales.In(a.language()).MatchRule(), conn.GetRule())
								a.line(locales.In(a.language()).Outbound(), conn.GetOutbound())
								a.line(locales.In(a.language()).Chain(), strings.Join(conn.GetChainList(), " → "))
							})
							if process := conn.GetProcessInfo(); process != nil {
								a.card(locales.In(a.language()).Process(), func() {
									a.line("PID", fmt.Sprint(process.GetProcessId()))
									a.line(locales.In(a.language()).User(), process.GetUserName())
								})
							}
							if row.ClosedAt == 0 {
								transitionedButton(locales.In(a.language()).CloseConnection()).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
									connID := conn.GetId()
									a.rpc("close-"+connID, func(ctx context.Context, client *api.Client) error { return client.CloseConnection(ctx, connID) })
									detailID.Set("")
								})
							}
						})
					})
				})
			})
		})
	})
}
