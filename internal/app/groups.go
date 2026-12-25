package app

import (
	"context"
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/locales"
)

type groupExpandOverride struct {
	expanded   bool
	generation uint64
}

func (a *App) groupExpanded(group *daemon.Group) bool {
	if group == nil {
		return false
	}
	if override, ok := a.groupExpandOverrides[group.GetTag()]; ok && override.generation == a.generation {
		return override.expanded
	}
	return group.GetIsExpand()
}

func (a *App) confirmGroupExpansion(groups []*daemon.Group) {
	changed := false
	for _, group := range groups {
		if group == nil {
			continue
		}
		tag := group.GetTag()
		if override, ok := a.groupExpandOverrides[tag]; ok && (override.generation != a.generation || override.expanded == group.GetIsExpand()) {
			delete(a.groupExpandOverrides, tag)
			changed = true
		}
	}
	if changed {
		a.touchGroupExpand()
	}
}

func (a *App) rollbackGroupExpansion(tag string, generation uint64, expanded bool) {
	if override, ok := a.groupExpandOverrides[tag]; ok && override.generation == generation && override.expanded == expanded {
		delete(a.groupExpandOverrides, tag)
		a.touchGroupExpand()
	}
}

func (a *App) toggleGroup(group *daemon.Group) {
	if group == nil {
		return
	}
	tag := group.GetTag()
	key := "expand-" + tag
	if a.busy[key] {
		return
	}
	next := !a.groupExpanded(group)
	generation := a.generation
	if a.groupExpandOverrides == nil {
		a.groupExpandOverrides = make(map[string]groupExpandOverride)
	}
	a.groupExpandOverrides[tag] = groupExpandOverride{expanded: next, generation: generation}
	a.touchGroupExpand()
	a.rpcWithCallbacks(key, func(ctx context.Context, client *api.Client) error {
		return client.SetGroupExpand(ctx, tag, next)
	}, nil, func(err error) {
		if generation == a.generation {
			a.rollbackGroupExpansion(tag, generation, next)
			a.fail(err)
		}
	})
}

func (a *App) groups() {
	c := ui.Current()
	size := c.Size()
	groupsField := a.snapshot.Field(func(sn *api.Snapshot) *[]*daemon.Group { return &sn.Groups })
	isEmpty := a.snapshot.Select(func(sn *api.Snapshot) bool { return len(sn.Groups) == 0 })

	ui.Show(isEmpty.Get, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(pagePadding), s.Gap(pageGap)).Children(func() {
			a.pageTitle(locales.In(a.language()).Groups(), nil)
			a.unsupported("groups")
			a.empty(locales.In(a.language()).NoGroups())
		})
	}, func() {
		pageScroll(16, true, func() {
			a.pageTitle(locales.In(a.language()).Groups(), nil)
			a.unsupported("groups")
			ui.ForStore(groupsField, func(g *daemon.Group) string { return g.GetTag() }, func(group *ui.Store[*daemon.Group]) {
				tag := group.Peek().GetTag()
				groupType := group.Select(func(g **daemon.Group) string { return (*g).GetType() })
				itemCount := group.Select(func(g **daemon.Group) string { return fmt.Sprint(len((*g).GetItems())) })
				selectable := group.Select(func(g **daemon.Group) bool { return (*g).GetSelectable() })
				selectedTag := group.Select(func(g **daemon.Group) string { return (*g).GetSelected() })
				selectedSel := ui.NewSelector(selectedTag)
				isExpandServer := group.Select(func(g **daemon.Group) bool { return (*g).GetIsExpand() })
				expanded := ui.NewMemo(func() bool {
					a.groupExpandRev.Get()
					if override, ok := a.groupExpandOverrides[tag]; ok && override.generation == a.generation {
						return override.expanded
					}
					return isExpandServer.Get()
				})
				itemsField := group.Field(func(g **daemon.Group) *[]*daemon.GroupItem { return &(*g).Items })

				ui.Column().Key(tag).Style(
					s.Width(s.Fill),
					s.Padding(20),
					s.Gap(16),
					s.Radius(16),
					s.Background(colorCard),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.Border),
				).Children(func() {
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Text(tag).Style(s.FontWeight(s.Bold))
						a.labelDyn(groupType.Get).Style(s.Grow(1))
						a.pillDyn(itemCount.Get, func() s.Color { return s.Palette.TextMuted })
						a.iconButtonDisabledFn("test-"+tag, locales.In(a.language()).UrlTest(), "speed", func() bool {
							a.busyRev.Get()
							return a.busy["test-"+tag]
						}, func() {
							a.rpc("test-"+tag, func(ctx context.Context, client *api.Client) error { return client.URLTest(ctx, tag) })
						})
						ui.Show(expanded.Get, func() {
							a.iconButtonDisabledFn("expand-"+tag, locales.In(a.language()).Collapse(), "expand_less", func() bool {
								a.busyRev.Get()
								return a.busy["expand-"+tag]
							}, func() {
								a.toggleGroup(group.Peek())
							})
						}, func() {
							a.iconButtonDisabledFn("expand-"+tag, locales.In(a.language()).Expand(), "expand_more", func() bool {
								a.busyRev.Get()
								return a.busy["expand-"+tag]
							}, func() {
								a.toggleGroup(group.Peek())
							})
						})
					})

					ui.Show(expanded.Get, func() {
						ui.Row().Key("group-items-"+tag).Style(s.Wrap(true), s.Align(s.Stretch), s.Gap(9), s.Width(s.Fill), groupContentTransition).Children(func() {
							ui.ForStore(itemsField, func(it *daemon.GroupItem) string { return it.GetTag() }, func(item *ui.Store[*daemon.GroupItem]) {
								itemTag := item.Peek().GetTag()
								itemType := item.Select(func(it **daemon.GroupItem) string { return (*it).GetType() })
								delay := item.Select(func(it **daemon.GroupItem) int32 { return (*it).GetUrlTestDelay() })

								b := ui.ButtonBase().Key(itemTag).Label(itemTag).Style(
									s.Basis(func() s.Length { return s.Px(groupItemMinWidth(size.Get().Width)) }),
									s.Grow(1),
									s.MinWidth(0),
									s.Padding(12),
									s.Radius(10),
									s.BorderWidth(1),
									s.BorderColor(func() s.Color {
										if selectedSel.Is(itemTag) {
											return s.Palette.Accent
										}
										return s.Palette.Border
									}),
									s.Background(func() s.Color {
										if selectedSel.Is(itemTag) {
											return s.Palette.SurfacePressed
										}
										return s.Color{}
									}),
									s.Hover(s.Background(s.Palette.SurfaceHover)),
									s.MinHeight(68),
									interactionTransition,
								)
								b.Children(func() {
									ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
										ui.Text(itemTag).Style(s.SingleLine(true))
										ui.Row().Style(s.Gap(6)).Children(func() {
											a.labelDyn(itemType.Get).Style(s.FontSize(11), s.Grow(1))
											ui.Show(func() bool { return delay.Get() > 0 }, func() {
												ui.Text(func() string {
													return fmt.Sprintf("%d ms", delay.Get())
												}).Style(
													s.Font("monospace"),
													s.FontSize(11),
													s.TextColor(func() s.Color { return a.delayColor(delay.Get()) }),
												)
											})
										})
									})
								})
								b.Disabled(func() bool {
									a.busyRev.Get()
									return !selectable.Get() || a.busy["select-"+tag]
								}).OnClick(func() {
									if itemTag != selectedTag.Peek() {
										a.rpc("select-"+tag, func(ctx context.Context, client *api.Client) error {
											return client.SelectOutbound(ctx, tag, itemTag)
										})
									}
								})
								b.ContextMenu(func(m *ui.Menu) {
									m.Item(locales.In(a.language()).UrlTest()).OnClick(func() {
										a.rpc("node-test-"+itemTag, func(ctx context.Context, client *api.Client) error { return client.URLTest(ctx, itemTag) })
									})
								})
							})
						})
					}, func() {
						ui.Row().Key("group-dots-"+tag).Style(s.Gap(5), s.Wrap(true), groupContentTransition).Children(func() {
							ui.ForStore(itemsField, func(it *daemon.GroupItem) string { return it.GetTag() }, func(item *ui.Store[*daemon.GroupItem]) {
								itemTag := item.Peek().GetTag()
								delay := item.Select(func(it **daemon.GroupItem) int32 { return (*it).GetUrlTestDelay() })
								dot := ui.Box().Style(
									s.Width(11),
									s.Height(11),
									s.Radius(3),
									s.Background(func() s.Color { return a.delayColor(delay.Get()) }),
								).Tooltip(func() string {
									if d := delay.Get(); d > 0 {
										return fmt.Sprintf("%s · %d ms", itemTag, d)
									}
									return itemTag
								}).DrawOver(func(p *ui.Painter, r ui.Rect) {
									if selectedTag.Peek() == itemTag {
										p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: 3, H: 3}, s.Hex("#ffffff"), 2)
									}
								})
								ui.Effect(func() {
									selectedSel.Is(itemTag)
									dot.Repaint()
								})
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) delayColor(delay int32) s.Color {
	if delay <= 0 {
		return colorFaint
	}
	if delay < 800 {
		return s.Palette.Success
	}
	if delay < 1500 {
		return s.Palette.Warning
	}
	return colorBad
}
