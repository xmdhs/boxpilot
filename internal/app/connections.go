package app

import (
	"context"
	"fmt"
	"slices"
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

	filterOptions := []string{locales.In(a.language()).Active(), locales.In(a.language()).Closed(), locales.In(a.language()).All()}
	filterOption, onFilterChange := bindOptionSelect(filterField.Get, "active", []string{"active", "closed", "all"}, filterOptions, func(val string) {
		a.settings.Update(func(st *storage.Settings) { st.ConnectionFilter = val })
		a.saveSettings()
	})
	sortOptions := []string{locales.In(a.language()).ByDate(), locales.In(a.language()).ByTraffic(), locales.In(a.language()).ByTrafficTotal()}
	sortOption, onSortChange := bindOptionSelect(sortField.Get, "date", []string{"date", "traffic", "trafficTotal"}, sortOptions, func(val string) {
		a.settings.Update(func(st *storage.Settings) { st.ConnectionSort = val })
		a.saveSettings()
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
			ui.Select(filterOption, filterOptions).Key("connection-filter").Style(s.Width(100), s.NoShrink(true)).Label(locales.In(a.language()).State()).OnChange(onFilterChange)
			ui.Select(sortOption, sortOptions).Key("connection-sort").Style(s.Width(125), s.NoShrink(true)).Label(locales.In(a.language()).SortBy()).OnChange(onSortChange)
		})

		a.unsupported("connections")
	})

	connsField := a.snapshot.Field(func(sn *api.Snapshot) *[]model.ConnectionRow { return &sn.Connections })
	allByID := ui.NewMemoFunc(func() map[string]model.ConnectionRow {
		list := connsField.Get()
		m := make(map[string]model.ConnectionRow, len(list))
		for _, r := range list {
			if r.Connection != nil {
				m[r.Connection.GetId()] = r
			}
		}
		return m
	}, nil)
	rowIDs := ui.NewMemoFunc(func() []string {
		filtered := model.FilterConnections(connsField.Get(), a.connectionQuery.Get(), filterField.Get(), sortField.Get())
		ids := make([]string, len(filtered))
		for i, r := range filtered {
			ids[i] = r.Connection.GetId()
		}
		return ids
	}, func(a, b []string) bool {
		return slices.Equal(a, b)
	})

	activeLabel := locales.In(a.language()).Active()
	closedLabel := locales.In(a.language()).Closed()

	ui.List(rowIDs, func(id string) string {
		return id
	}, func(id string, _ ui.ListRow) {
		initial, ok := allByID.Peek()[id]
		if !ok || initial.Connection == nil {
			return
		}
		conn := initial.Connection
		uplinkRate := ui.NewMemo(func() string {
			if r, ok := allByID.Get()[id]; ok {
				return model.FormatBytes(r.UplinkRate) + "/s"
			}
			return "0 B/s"
		})
		downlinkRate := ui.NewMemo(func() string {
			if r, ok := allByID.Get()[id]; ok {
				return model.FormatBytes(r.DownlinkRate) + "/s"
			}
			return "0 B/s"
		})
		uplinkTotal := ui.NewMemo(func() string {
			if r, ok := allByID.Get()[id]; ok {
				return model.FormatBytes(r.UplinkTotal)
			}
			return "0 B"
		})
		downlinkTotal := ui.NewMemo(func() string {
			if r, ok := allByID.Get()[id]; ok {
				return model.FormatBytes(r.DownlinkTotal)
			}
			return "0 B"
		})
		closed := ui.NewMemo(func() bool {
			if r, ok := allByID.Get()[id]; ok {
				return r.ClosedAt != 0
			}
			return false
		})

		b := ui.ButtonBase().Key(id).Label(id).Style(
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
					a.pillDyn(func() string {
						if closed.Get() {
							return closedLabel
						}
						return activeLabel
					}, func() s.Color {
						if closed.Get() {
							return s.Palette.Danger
						}
						return s.Palette.Success
					})
				})
				ui.Row().Style(s.Gap(20)).Children(func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Grow(1)).Children(func() {
						ui.Icon(icons["upload"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(uplinkRate.Get).Style(s.Font("monospace"), s.FontSize(11))
						ui.Icon(icons["download"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						ui.Text(downlinkRate.Get).Style(s.Font("monospace"), s.FontSize(11))
					})
					a.label(conn.GetInboundType() + " / " + conn.GetInbound()).Style(s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(16)).Children(func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Grow(1)).Children(func() {
						ui.Icon(icons["upload"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						a.labelDyn(uplinkTotal.Get).Style(s.Font("monospace"))
						ui.Icon(icons["download"]).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
						a.labelDyn(downlinkTotal.Get).Style(s.Font("monospace"))
					})
					a.label(conn.GetOutbound()).Style(s.SingleLine(true))
				})
			})
		})
		b.OnClick(func() { detailID.Set(id) })
	}).KeepOffset(true).Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, pagePadding, pagePadding, pagePadding), s.Gap(8)).Key("connections-list")

	ui.Show(func() bool { return len(rowIDs.Get()) == 0 }, func() {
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
		_, ok := allByID.Get()[id]
		return ok
	}, func() {
		a.connectionDetail(allByID, detailID)
	})
}

func (a *App) connectionDetail(allByID *ui.Memo[map[string]model.ConnectionRow], detailID *ui.Signal[string]) {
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
					ui.DynamicOn(detailID.Get, func(id string) {
						if id == "" {
							return
						}
						initial, ok := allByID.Peek()[id]
						if !ok || initial.Connection == nil {
							return
						}
						conn := initial.Connection
						uplinkTotal := ui.NewMemo(func() string {
							if r, ok := allByID.Get()[id]; ok {
								return model.FormatBytes(r.UplinkTotal)
							}
							return ""
						})
						downlinkTotal := ui.NewMemo(func() string {
							if r, ok := allByID.Get()[id]; ok {
								return model.FormatBytes(r.DownlinkTotal)
							}
							return ""
						})
						closedAt := ui.NewMemo(func() int64 {
							if r, ok := allByID.Get()[id]; ok {
								return r.ClosedAt
							}
							return 0
						})
						closedText := ui.NewMemo(func() string {
							if ts := closedAt.Get(); ts > 0 {
								return time.UnixMilli(ts).Format("2006-01-02 15:04:05")
							}
							return ""
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(0, 24, 24, 24)).Children(func() {
							a.label(conn.GetId()).Selectable()
							a.card(locales.In(a.language()).Traffic(), func() {
								a.line(locales.In(a.language()).CreatedAt(), time.UnixMilli(conn.GetCreatedAt()).Format("2006-01-02 15:04:05"))
								a.lineDyn(locales.In(a.language()).Uplink(), uplinkTotal.Get)
								a.lineDyn(locales.In(a.language()).Downlink(), downlinkTotal.Get)
								a.lineDyn(locales.In(a.language()).Closed(), closedText.Get)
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
							ui.Show(func() bool { return closedAt.Get() == 0 }, func() {
								transitionedButton(locales.In(a.language()).CloseConnection()).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
									a.rpc("close-"+id, func(ctx context.Context, client *api.Client) error { return client.CloseConnection(ctx, id) })
									detailID.Set("")
								})
							})
						})
					})
				})
			})
		})
	})
}

func bindOptionSelect(get func() string, fallback string, values, labels []string, onSelect func(string)) (*ui.Signal[string], func()) {
	sig := ui.NewSignal(labels[0])
	ui.Watch(func() string {
		cur := get()
		if cur == "" {
			cur = fallback
		}
		for i, v := range values {
			if cur == v {
				return labels[i]
			}
		}
		return labels[0]
	}, func(v, _ string) { sig.Set(v) })
	return sig, func() {
		selected := sig.Peek()
		for i, label := range labels {
			if selected == label {
				onSelect(values[i])
				return
			}
		}
	}
}
