package app

import (
	"context"
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) runningProfileName() string {
	for _, profile := range a.core.profiles {
		if profile.ID == a.core.profileID {
			return profile.Name
		}
	}
	return a.core.profileID
}

func (a *App) selectProfile(profile core.Profile) {
	a.settings.Update(func(st *storage.Settings) { st.ProfileID = profile.ID })
	a.saveSettings()
	if a.desktop != nil {
		a.desktop.RefreshMenu()
	}
}

func (a *App) profileInUse(id string) bool {
	if a.busy["core-start"] || a.busy["core-stop"] || a.busy["remote-profile-restart"] {
		return true
	}
	return id == a.core.profileID && (a.core.state.Phase == "running" || a.core.state.Phase == "stopping")
}

func (a *App) deleteProfile(profile core.Profile) {
	if a.profileInUse(profile.ID) {
		a.fail(errors.New(locales.In(a.language()).StopTheCoreBeforeDeletingItsConfiguration()))
		return
	}
	a.confirm(locales.In(a.language()).DeleteProfile(), profile.Name, func() {
		// 菜单和确认框都可能停留一段时间，执行前再次检查实际运行配置。
		if a.profileInUse(profile.ID) {
			a.fail(errors.New(locales.In(a.language()).StopTheCoreBeforeDeletingItsConfiguration()))
			return
		}
		a.do("delete-profile", func(context.Context) error {
			return core.DeleteProfile(a.root, profile.ID)
		}, func() {
			if a.settings.Peek().ProfileID == profile.ID {
				a.settings.Update(func(st *storage.Settings) { st.ProfileID = "" })
				a.saveSettings()
			}
			a.refreshLocal()
		})
	})
}

func (a *App) profileRow(profile core.Profile) {
	profileIDField := a.settings.Field(func(st *storage.Settings) *string { return &st.ProfileID })
	isSelected := func() bool {
		return profile.ID == profileIDField.Get()
	}
	isRunning := func() bool {
		a.core.rev.Get()
		return profile.ID == a.core.profileID && a.core.state.Phase == "running"
	}

	ui.Row().Key("profile-row-"+profile.ID).Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(10),
		s.Radius(12),
		s.Background(func() s.Color {
			if isSelected() {
				return s.Palette.SurfacePressed
			}
			return colorCard
		}),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if isSelected() {
				return s.Palette.Accent.Alpha(.35)
			}
			return s.Palette.Border
		}),
		interactionTransition,
	).Children(func() {
		selectLabel := locales.In(a.language()).SelectProfile() + ": " + profile.Name
		selectButton := ui.ButtonBase().Key("profile-select-"+profile.ID).Label(selectLabel).Tooltip(selectLabel).Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.MinWidth(0),
			s.Padding(4),
			s.Radius(8),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			interactionTransition,
		)
		selectButton.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Show(isSelected, func() {
					ui.Text("✓").Style(s.Width(20), s.TextColor(s.Palette.Accent), s.FontSize(18), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center))
				}, func() {
					ui.Box().Style(s.Width(18), s.Height(18), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Text(profile.Name).Style(s.SingleLine(true), s.FontWeight(s.Bold)).Tooltip(profile.Name)
					ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ui.Show(isRunning, func() {
							a.pill(locales.In(a.language()).Running(), s.Palette.Success)
						})
						ui.Show(func() bool {
							return isSelected() && a.core.state.Phase == "running" && !isRunning()
						}, func() {
							a.pill(locales.In(a.language()).SelectedNextStart(), s.Palette.Accent)
						})
						if profile.Type == "remote" {
							updated := locales.In(a.language()).NotUpdatedYet()
							if !profile.LastUpdated.IsZero() {
								updated = profile.LastUpdated.Format("2006-01-02 15:04")
							}
							a.label(locales.In(a.language()).Remote() + " · " + updated)
						} else {
							a.label(locales.In(a.language()).Local())
						}
					})
				})
			})
		})
		selectButton.OnClick(func() { a.selectProfile(profile) })
		ui.PopoverMenuButton(locales.In(a.language()).More(), func(m *ui.Menu) {
			m.MaxWidth(260)
			m.Item(locales.In(a.language()).EditProfile()).OnClick(func() {
				a.editProfile(profile)
			})
			if profile.Type == "remote" {
				m.Item(locales.In(a.language()).UpdateProfile()).Disabled(a.busy["remote-update-"+profile.ID] || a.busy["remote-profile-restart"]).OnClick(func() {
					a.updateRemoteProfile(profile)
				})
			}
			m.Item(locales.In(a.language()).DuplicateProfile()).Disabled(a.busy["copy-profile"]).OnClick(func() {
				a.duplicateProfile(profile)
			})
			m.Separator()
			m.Item(locales.In(a.language()).DeleteProfile()).Danger().Disabled(a.profileInUse(profile.ID) || a.busy["delete-profile"]).OnClick(func() {
				a.deleteProfile(profile)
			})
		}).Key("profile-actions-" + profile.ID).
			Label(locales.In(a.language()).ProfileActions() + ": " + profile.Name)
	})
}

func (a *App) coreManagementCard() {
	corePathField := a.settings.Field(func(st *storage.Settings) *string { return &st.CorePath })
	a.card(locales.In(a.language()).CoreManagement(), func() {
		ui.Show(func() bool {
			return corePathField.Get() != ""
		}, func() {
			a.labelDyn(corePathField.Get).Style(s.SingleLine(true)).Tooltip(corePathField.Get)
		}, func() {
			a.label(locales.In(a.language()).SelectAnExistingCoreOrInstallAReleaseFirst())
		})
		ui.Collapsible(locales.In(a.language()).ExecutableReleases(), a.core.managerOpen, func() {
			a.coreBinarySettings()
		}).Key("core-management").Style(s.Width(s.Fill))
		ui.Show(func() bool {
			a.busyRev.Get()
			return a.busy["install"]
		}, func() {
			a.coreDownloadProgress()
		})
	})
}

func (a *App) coreBinarySettings() {
	corePathField := a.settings.Field(func(st *storage.Settings) *string { return &st.CorePath })
	corePath := ui.NewSignal(corePathField.Peek())
	ui.Watch(corePathField.Get, func(v, _ string) {
		corePath.Set(v)
	})

	a.field(locales.In(a.language()).SelectedExecutable(), func() {
		transitionedSelect(corePath, func() []string {
			a.core.rev.Get()
			cur := corePathField.Get()
			paths := []string{""}
			for _, version := range a.core.installed {
				paths = append(paths, version.Path)
			}
			if cur != "" && !includes(paths, cur) {
				paths = append(paths, cur)
			}
			return paths
		}).Style(s.Width(s.Fill)).Label(locales.In(a.language()).CorePath()).OnChange(func() {
			next := corePath.Peek()
			a.settings.Update(func(st *storage.Settings) { st.CorePath = next })
			a.saveSettings()
		})
	})

	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.TextInput(a.core.externalBinary).Placeholder(locales.In(a.language()).AbsolutePathToAnExistingSingBoxBinary()).Style(interactionTransition, s.Width(s.Fill), s.MinWidth(0)).Label(locales.In(a.language()).ExistingBinaryPath())
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			transitionedButton(locales.In(a.language()).Browse()).OnClick(a.browseCore)
			transitionedButton(locales.In(a.language()).VerifyUse()).Disabled(func() bool {
				a.busyRev.Get()
				return a.busy["inspect"] || tidy(a.core.externalBinary.Get()) == ""
			}).OnClick(a.inspectCore)
		})
	})

	releaseOptions := []string{locales.In(a.language()).Stable(), locales.In(a.language()).Beta()}
	releaseTrack := ui.NewSignal(releaseOptions[0])
	ui.Watch(func() string {
		a.core.rev.Get()
		if a.core.releaseChannel == "prerelease" {
			return releaseOptions[1]
		}
		return releaseOptions[0]
	}, func(v, _ string) {
		releaseTrack.Set(v)
	})

	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
		transitionedSelect(releaseTrack, releaseOptions).Style(s.Width(130)).Label(locales.In(a.language()).UpdateTrack()).OnChange(func() {
			if releaseTrack.Peek() == releaseOptions[1] {
				a.core.releaseChannel = "prerelease"
			} else {
				a.core.releaseChannel = "stable"
			}
			a.touchCore()
		})
		transitionedButton(locales.In(a.language()).CheckUpdate()).Disabled(func() bool {
			a.busyRev.Get()
			return a.busy["releases"]
		}).OnClick(a.checkReleases)
		ui.Show(func() bool {
			a.busyRev.Get()
			return a.busy["releases"]
		}, func() {
			ui.Spinner()
		})
	})

	ui.Show(func() bool {
		a.core.rev.Get()
		return a.core.releaseChannel == "prerelease"
	}, func() {
		a.label(locales.In(a.language()).PrereleaseBuildsMayBeUnstableReviewTheVersionBeforeInstalling())
	})

	releaseVersionsFn := func() []string {
		versions := make([]string, len(a.core.releases))
		for i, release := range a.core.releases {
			versions[i] = release.Version
			if release.Prerelease {
				versions[i] += " (" + locales.In(a.language()).Beta() + ")"
			}
		}
		return versions
	}
	ui.Watch(func() string {
		a.core.rev.Get()
		versions := releaseVersionsFn()
		if len(versions) == 0 {
			return ""
		}
		cur := a.core.releaseChoice.Peek()
		if cur == "" || !includes(versions, cur) {
			return versions[0]
		}
		return cur
	}, func(v, _ string) {
		if v != "" && a.core.releaseChoice.Peek() != v {
			a.core.releaseChoice.Set(v)
		}
	})

	ui.Show(func() bool {
		a.core.rev.Get()
		return len(a.core.releases) > 0
	}, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			transitionedSelect(a.core.releaseChoice, func() []string {
				a.core.rev.Get()
				return releaseVersionsFn()
			}).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Version())
			transitionedPrimaryButton(locales.In(a.language()).Install()).Style(s.AlignSelf(s.Start)).Disabled(func() bool {
				a.busyRev.Get()
				return a.busy["install"]
			}).OnClick(func() {
				a.confirm(locales.In(a.language()).Install(), locales.In(a.language()).DownloadFromOfficialReleasesVerifySHA256AndInstallTheCoreWillNotStartOrRestartAutomatically()+"\n"+a.core.releaseChoice.Peek(), a.installCore)
			})
		})
	})
}
