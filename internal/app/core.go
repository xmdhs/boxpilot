package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) coreView() {
	a.pageTitle(locales.In(a.language()).Core(), func() {
		transitionedButton(locales.In(a.language()).Refresh()).Disabled(func() bool {
			a.busyRev.Get()
			return a.busy["local-files"]
		}).OnClick(a.refreshLocal)
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(18)).Children(func() {
			if core.ElevatedCoreSupported() {
				elevateField := a.settings.Field(func(st *storage.Settings) *bool { return &st.ElevateCore })
				elevate := ui.NewSignal(elevateField.Peek())
				ui.Watch(elevateField.Get, func(v, _ bool) {
					elevate.Set(v)
				})
				a.card(locales.In(a.language()).RunSingBoxAsAdministrator(), func() {
					transitionedSwitch(elevate, locales.In(a.language()).RunSingBoxAsAdministrator()).Disabled(func() bool {
						a.busyRev.Get()
						a.coreRev.Get()
						return a.busy["core-start"] || a.busy["core-stop"] || a.coreState.Phase == "running" || a.coreState.Phase == "starting"
					}).OnChange(func() {
						next := elevate.Peek()
						a.settings.Update(func(st *storage.Settings) { st.ElevateCore = next })
						a.saveSettings()
						a.replaceCoreController()
					})
					a.label(locales.In(a.language()).WindowsUserAccountControlAsksForApprovalWhenSingBoxStartsAndAgainWhenItStopsBoxPilotItselfDoesNotRunAsAdministrator())
				})
			}

			ui.Show(func() bool {
				a.coreRev.Get()
				return len(a.cpuCoreGroups) > 1
			}, func() {
				cpuOptionsFn := func() ([]string, []string) {
					values := []string{locales.In(a.language()).AutomaticLetWindowsSchedule()}
					keys := []string{"auto"}
					for _, group := range a.cpuCoreGroups {
						values = append(values, a.cpuCoreGroupLabel(group))
						keys = append(keys, group.Key)
					}
					return values, keys
				}
				selectedCPU := ui.NewSignal(locales.In(a.language()).AutomaticLetWindowsSchedule())
				ui.Watch(func() string {
					a.coreRev.Get()
					values, keys := cpuOptionsFn()
					for i, key := range keys {
						if key == a.cpuCoreChoice {
							return values[i]
						}
					}
					return values[0]
				}, func(v, _ string) {
					selectedCPU.Set(v)
				})
				a.card(locales.In(a.language()).CpuScheduling(), func() {
					transitionedSelect(selectedCPU, func() []string {
						a.coreRev.Get()
						values, _ := cpuOptionsFn()
						return values
					}).Style(s.Width(s.Fill)).Label(locales.In(a.language()).CoreType()).OnChange(func() {
						chosen := selectedCPU.Peek()
						values, keys := cpuOptionsFn()
						for i, value := range values {
							if value == chosen {
								a.cpuCoreChoice = keys[i]
								choice := keys[i]
								a.settings.Update(func(st *storage.Settings) { st.CPUCoreChoice = choice })
								a.saveSettings()
								break
							}
						}
					})
					transitionedPrimaryButton(locales.In(a.language()).ApplyToLocalSingBox()).Disabled(func() bool {
						a.busyRev.Get()
						a.coreRev.Get()
						return a.busy["cpu-core-selection"] || a.coreState.Phase != "running"
					}).OnClick(a.applyCPUCoreChoice)
					a.label(locales.In(a.language()).OnlyAffectsTheLocalProcessManagedByBoxPilotCPUSetsAreASoftSchedulingPreferenceNotStrictAffinityTheChoiceIsRememberedAndReappliedAfterRestartInAdministratorModeApplyingCPUSetsUsesASeparateOneShotUACElevatedAction())
				})
			})

			a.card(locales.In(a.language()).Service(), func() {
				a.pillDyn(func() string {
					a.coreRev.Get()
					return a.corePhase()
				}, func() s.Color {
					a.coreRev.Get()
					return a.statusColor(a.coreState.Phase)
				})
				profileIDField := a.settings.Field(func(st *storage.Settings) *string { return &st.ProfileID })
				ui.Dynamic(func() {
					a.coreRev.Get()
					selectedProfileID := profileIDField.Get()
					a.line(locales.In(a.language()).Version(), a.coreState.Version)
					if a.coreState.Phase == "running" {
						a.line(locales.In(a.language()).RunningProfile(), a.runningProfileName())
						if a.coreProfileID != "" && selectedProfileID != "" && selectedProfileID != a.coreProfileID {
							a.label(locales.In(a.language()).AnotherProfileIsSelectedTheRunningCoreIsUnchangedUntilTheNextStart())
						}
					}
					if a.coreState.PID > 0 {
						a.line("PID", fmt.Sprint(a.coreState.PID))
					}
					if a.coreState.URL != "" {
						a.line("API", a.coreState.URL)
					}
				})
				ui.Show(func() bool {
					a.coreRev.Get()
					return a.coreState.Error != ""
				}, func() {
					ui.Text(func() string {
						a.coreRev.Get()
						return a.coreState.Error
					}).Style(s.TextColor(s.Palette.Danger), s.FontSize(12)).Selectable()
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
					transitionedPrimaryButton(locales.In(a.language()).Start()).Disabled(func() bool {
						a.busyRev.Get()
						a.coreRev.Get()
						return a.busy["core-start"] || a.busy["core-stop"] || a.busy["remote-profile-restart"] || a.busy["cpu-core-detection"] || a.coreState.Phase == "running" || a.closing.Get()
					}).OnClick(func() { a.startCore(false) })
					transitionedButton(locales.In(a.language()).Stop()).Disabled(func() bool {
						a.busyRev.Get()
						a.coreRev.Get()
						return a.busy["core-stop"] || a.coreState.Phase == "stopped" || a.coreState.Phase == ""
					}).OnClick(a.stopCore)
				})
				a.label(locales.In(a.language()).OnlyChildProcessesStartedHereAreManagedQuitStopsTheCoreHidingKeepsItRunning())
			})

			a.coreManagementCard()

			ui.Show(func() bool {
				a.coreRev.Get()
				return a.coreState.Output != ""
			}, func() {
				a.card(locales.In(a.language()).Logs(), func() {
					ui.Text(func() string {
						a.coreRev.Get()
						return a.coreState.Output
					}).Style(s.Font("monospace"), s.FontSize(11), s.MaxHeight(240)).Selectable()
				})
			})
		})
	})
}

func (a *App) coreDownloadProgress() {
	ui.ProgressBar(func() float64 {
		a.coreRev.Get()
		if a.downloadTotal > 0 {
			return float64(a.downloadDone) / float64(a.downloadTotal)
		}
		return -1
	}).Style(s.Width(s.Fill))
	a.labelDyn(func() string {
		a.coreRev.Get()
		return fmt.Sprintf("%d / %d bytes", a.downloadDone, a.downloadTotal)
	})
	transitionedButton(locales.In(a.language()).CancelDownload()).OnClick(func() {
		if cancel := a.jobs["install"]; cancel != nil {
			cancel()
		}
	})
}

func (a *App) corePhase() string {
	switch a.coreState.Phase {
	case "running":
		return locales.In(a.language()).ServiceIsRunning()
	case "starting":
		return locales.In(a.language()).ServiceStarting()
	case "checking":
		return locales.In(a.language()).Checking()
	case "stopping":
		return locales.In(a.language()).ServiceStopping()
	case "error":
		return locales.In(a.language()).Error()
	}
	return locales.In(a.language()).ServiceNotStarted()
}

func (a *App) checkReleases() {
	var releases []core.Release
	include := a.releaseChannel == "prerelease"
	a.do("releases", func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		var err error
		releases, err = core.Releases(ctx, include)
		return err
	}, func() {
		a.releases = releases
		a.releaseChoice.Set("")
		a.touchCore()
	})
}

func (a *App) installCore() {
	var selected core.Release
	found := false
	choice := a.releaseChoice.Peek()
	for _, r := range a.releases {
		label := r.Version
		if r.Prerelease {
			label += " (" + locales.In(a.language()).Beta() + ")"
		}
		if label == choice {
			selected = r
			found = true
			break
		}
	}
	if !found {
		return
	}
	a.downloadDone = 0
	a.downloadTotal = selected.Size
	a.touchCore()
	var installed core.Installed
	a.do("install", func(ctx context.Context) error {
		var err error
		lastProgress := time.Time{}
		installed, err = core.Install(ctx, a.root, selected, func(done, total int64) {
			if time.Since(lastProgress) < 100*time.Millisecond && done != total {
				return
			}
			lastProgress = time.Now()
			a.post(func() { a.downloadDone = done; a.downloadTotal = total; a.touchCore() })
		})
		return err
	}, func() {
		a.settings.Update(func(st *storage.Settings) { st.CorePath = installed.Path })
		a.saveSettings()
		a.refreshLocal()
	})
}

func (a *App) browseCore() {
	parent := a.win
	var paths []string
	a.do("browse-core", func(context.Context) error {
		var err error
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "Open"})
		return err
	}, func() {
		if len(paths) > 0 {
			a.externalBinary.Set(paths[0])
		}
	})
}

func (a *App) inspectCore() {
	path := tidy(a.externalBinary.Peek())
	var installed core.Installed
	a.do("inspect", func(ctx context.Context) error { var err error; installed, err = core.Inspect(ctx, path); return err }, func() {
		a.settings.Update(func(st *storage.Settings) { st.CorePath = installed.Path })
		a.saveSettings()
	})
}

func (a *App) editProfile(p core.Profile) {
	var content string
	a.do("read-profile", func(context.Context) error { var err error; content, err = core.ReadProfile(p); return err }, func() {
		a.profileID = p.ID
		a.profileType = p.Type
		a.profileName.Set(p.Name)
		a.profileRemoteURL.Set(p.RemoteURL)
		a.profileAutoUpdate.Set(p.AutoUpdate)
		interval := p.AutoUpdateInterval
		if interval <= 0 {
			interval = defaultRemoteUpdateMinutes
		}
		a.profileAutoUpdateInterval.Set(strconv.Itoa(interval))
		a.profileLastUpdated = p.LastUpdated
		a.profileContent.Set(content)
		a.profileDirty = false
		a.touchCore()
		a.profileEditor.Set(true)
	})
}

func (a *App) duplicateProfile(p core.Profile) {
	a.do("copy-profile", func(context.Context) error {
		text, err := core.ReadProfile(p)
		if err != nil {
			return err
		}
		_, err = core.SaveProfile(a.root, "", p.Name+" (copy)", text)
		return err
	}, a.refreshLocal)
}

func (a *App) importProfile() {
	parent := a.win
	var paths []string
	var text string
	a.do("import-profile", func(context.Context) error {
		var err error
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "Import from File", Filters: []mygo.FileFilter{{Name: "JSON / JSONC", Extensions: []string{"json", "jsonc"}}}})
		if err != nil || len(paths) == 0 {
			return err
		}
		info, err := os.Stat(paths[0])
		if err != nil {
			return err
		}
		if info.Size() > 8<<20 {
			return errors.New(locales.In(a.language()).ConfigurationFileTooLarge())
		}
		data, err := os.ReadFile(paths[0])
		text = string(data)
		return err
	}, func() {
		if len(paths) > 0 {
			a.openImportedProfile(text)
		}
	})
}

func (a *App) openImportedProfile(text string) {
	a.profileID = ""
	a.profileType = "local"
	a.profileName.Set(locales.In(a.language()).ImportProfile())
	a.profileRemoteURL.Set("")
	a.profileAutoUpdate.Set(false)
	a.profileAutoUpdateInterval.Set("")
	a.profileLastUpdated = time.Time{}
	a.profileContent.Set(text)
	a.profileDirty = true
	a.touchCore()
	a.profileEditor.Set(true)
}

func (a *App) closeProfile() {
	if a.busy["save-profile"] {
		return
	}
	if a.profileDirty {
		a.confirmWithButton(locales.In(a.language()).UnsavedChanges(), locales.In(a.language()).YouHaveUnsavedChangesDoYouWantToDiscardThem(), locales.In(a.language()).Discard(), func() {
			a.profileDirty = false
			a.touchCore()
			a.profileEditor.Set(false)
		})
	} else {
		a.profileEditor.Set(false)
	}
}

func (a *App) profileForm() {
	size := ui.Current().Size()
	ui.Watch(a.profileEditor.Get, func(open, prev bool) {
		if prev && !open {
			if a.busy["save-profile"] {
				a.profileEditor.Set(true)
			} else if a.profileDirty {
				a.profileEditor.Set(true)
				a.closeProfile()
			}
		}
	})

	ui.DialogBase(a.profileEditor, func(back, panel ui.Element) {
		animateDialog(back, panel)
		back.Style(dialogBackdropStyle)
		panelAttrs := []s.Attr{
			s.Width(func() s.Length { return s.Px(min(900, size.Get().Width-32)) }),
			s.MaxHeight(func() s.Length { return s.Px(min(700, size.Get().Height-32)) }),
			s.Padding(22),
			s.Radius(20),
			s.Background(colorCard),
			s.Gap(12),
		}
		if a.profileType != "remote" {
			panelAttrs = append(panelAttrs, s.Height(func() s.Length { return s.Px(min(700, size.Get().Height-32)) }))
		}
		panel.Style(panelAttrs...)

		nameLabel := locales.In(a.language()).Name()
		if a.profileType == "remote" {
			nameLabel = locales.In(a.language()).LocalDisplayName()
		}
		saveBusy := func() bool {
			a.busyRev.Get()
			return a.busy["save-profile"]
		}

		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			title := locales.In(a.language()).EditContent()
			if a.profileType == "remote" {
				title = locales.In(a.language()).EditProfile()
			}
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.Grow(1))
			a.iconButton("close-editor", locales.In(a.language()).Close(), "×", a.closeProfile)
		})

		if a.profileType == "remote" {
			a.field(nameLabel, func() {
				ui.TextInput(a.profileName).Placeholder(locales.In(a.language()).DefaultsToTheURLHostnameWhenEmpty()).Key("profile-name").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Name()).OnChange(func() {
					a.profileDirty = true
				})
			})
			urlLabel := locales.In(a.language()).RemoteProfileURL()
			a.field(urlLabel, func() {
				ui.TextInput(a.profileRemoteURL).Placeholder("https://example.com/config.json").Key("profile-remote-url").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Url()).OnChange(func() {
					a.profileDirty = true
				})
			})
			transitionedCheckbox(a.profileAutoUpdate, locales.In(a.language()).AutoUpdate()).OnChange(func() {
				a.profileDirty = true
			})
			a.field(locales.In(a.language()).AutoUpdateInterval(), func() {
				ui.TextInput(a.profileAutoUpdateInterval).Placeholder(locales.In(a.language()).InMinutes()).Key("profile-update-interval").Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["save-profile"] || !a.profileAutoUpdate.Get()
				}).Style(s.Width(s.Fill)).OnChange(func() {
					a.profileDirty = true
				})
			})
			if !a.profileLastUpdated.IsZero() {
				a.line(locales.In(a.language()).LastUpdated(), a.profileLastUpdated.Format("2006-01-02 15:04"))
			}
		} else {
			ui.TextInput(a.profileName).Key("profile-name").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(nameLabel).OnChange(func() {
				a.profileDirty = true
			})
			ui.TextArea(a.profileContent).Key("profile-content-"+a.profileID).Disabled(saveBusy).Style(s.Font("monospace"), s.FontSize(12), s.Grow(1), s.Width(s.Fill)).Label(locales.In(a.language()).Configuration()).OnChange(func() {
				a.profileDirty = true
			})
			a.label(locales.In(a.language()).ConfigurationMayAffectTUNDNSRoutingAndListeners())
		}

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			if a.profileType != "remote" {
				corePathField := a.settings.Field(func(st *storage.Settings) *string { return &st.CorePath })
				transitionedButton(locales.In(a.language()).CheckConfiguration()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["check-profile"] || corePathField.Get() == ""
				}).OnClick(a.checkProfile)
			}
			ui.Spacer()
			transitionedButton(locales.In(a.language()).Cancel()).OnClick(a.closeProfile)
			saveAction := a.saveProfile
			if a.profileType == "remote" {
				saveAction = a.saveRemoteProfile
			}
			transitionedPrimaryButton(locales.In(a.language()).Save()).Disabled(saveBusy).OnClick(saveAction)
		})
	})
}

func (a *App) saveProfile() {
	id, name, text := a.profileID, tidy(a.profileName.Peek()), a.profileContent.Peek()
	if name == "" {
		a.fail(errors.New(locales.In(a.language()).Required()))
		return
	}
	var profile core.Profile
	a.do("save-profile", func(context.Context) error {
		var err error
		profile, err = core.SaveProfileWithMetadata(a.root, core.Profile{ID: id, Type: "local"}, name, text)
		return err
	}, func() {
		a.profileDirty = false
		a.profileEditor.Set(false)
		a.settings.Update(func(st *storage.Settings) { st.ProfileID = profile.ID })
		a.saveSettings()
		a.refreshLocal()
	})
}

func (a *App) checkProfile() {
	binary, text := a.settings.Peek().CorePath, a.profileContent.Peek()
	a.do("check-profile", func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		dir, err := os.MkdirTemp("", "boxpilot-check-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path := dir + string(os.PathSeparator) + "config.json"
		if err = os.WriteFile(path, []byte(text), 0600); err != nil {
			return err
		}
		_, err = core.Check(ctx, binary, path)
		return err
	}, nil)
}
