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
	pageHeader(func() {
		a.pageTitle(locales.In(a.language()).Core(), func() {
			transitionedButton(locales.In(a.language()).Refresh()).Disabled(func() bool {
				a.busyRev.Get()
				return a.busy["local-files"]
			}).OnClick(a.refreshLocal)
		})
	})

	pageScroll(18, false, func() {
		if core.ElevatedCoreSupported() {
			elevateField := a.settings.Field(func(st *storage.Settings) *bool { return &st.ElevateCore })
			elevate := ui.NewSignal(elevateField.Peek())
			ui.Watch(elevateField.Get, func(v, _ bool) {
				elevate.Set(v)
			})
			a.card(locales.In(a.language()).RunSingBoxAsAdministrator(), func() {
				transitionedSwitch(elevate, locales.In(a.language()).RunSingBoxAsAdministrator()).Disabled(func() bool {
					a.busyRev.Get()
					a.core.rev.Get()
					return a.busy["core-start"] || a.busy["core-stop"] || a.core.state.Phase == "running" || a.core.state.Phase == "starting"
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
			a.core.rev.Get()
			return len(a.core.cpuGroups) > 1
		}, func() {
			cpuOptionsFn := func() ([]string, []string) {
				values := []string{locales.In(a.language()).AutomaticLetWindowsSchedule()}
				keys := []string{"auto"}
				for _, group := range a.core.cpuGroups {
					values = append(values, a.cpuCoreGroupLabel(group))
					keys = append(keys, group.Key)
				}
				return values, keys
			}
			selectedCPU := ui.NewSignal(locales.In(a.language()).AutomaticLetWindowsSchedule())
			ui.Watch(func() string {
				a.core.rev.Get()
				values, keys := cpuOptionsFn()
				for i, key := range keys {
					if key == a.core.cpuChoice {
						return values[i]
					}
				}
				return values[0]
			}, func(v, _ string) {
				selectedCPU.Set(v)
			})
			a.card(locales.In(a.language()).CpuScheduling(), func() {
				transitionedSelect(selectedCPU, func() []string {
					a.core.rev.Get()
					values, _ := cpuOptionsFn()
					return values
				}).Style(s.Width(s.Fill)).Label(locales.In(a.language()).CoreType()).OnChange(func() {
					chosen := selectedCPU.Peek()
					values, keys := cpuOptionsFn()
					for i, value := range values {
						if value == chosen {
							a.core.cpuChoice = keys[i]
							choice := keys[i]
							a.settings.Update(func(st *storage.Settings) { st.CPUCoreChoice = choice })
							a.saveSettings()
							break
						}
					}
				})
				transitionedPrimaryButton(locales.In(a.language()).ApplyToLocalSingBox()).Disabled(func() bool {
					a.busyRev.Get()
					a.core.rev.Get()
					return a.busy["cpu-core-selection"] || a.core.state.Phase != "running"
				}).OnClick(a.applyCPUCoreChoice)
				a.label(locales.In(a.language()).OnlyAffectsTheLocalProcessManagedByBoxPilotCPUSetsAreASoftSchedulingPreferenceNotStrictAffinityTheChoiceIsRememberedAndReappliedAfterRestartInAdministratorModeApplyingCPUSetsUsesASeparateOneShotUACElevatedAction())
			})
		})

		a.card(locales.In(a.language()).Service(), func() {
			a.pillDyn(func() string {
				a.core.rev.Get()
				return a.corePhase()
			}, func() s.Color {
				a.core.rev.Get()
				return a.statusColor(a.core.state.Phase)
			})
			profileIDField := a.settings.Field(func(st *storage.Settings) *string { return &st.ProfileID })
			versionText := ui.NewMemo(func() string {
				a.core.rev.Get()
				return a.core.state.Version
			})
			runningProfileText := ui.NewMemo(func() string {
				a.core.rev.Get()
				if a.core.state.Phase != "running" {
					return ""
				}
				return a.runningProfileName()
			})
			profileMismatch := ui.NewMemo(func() bool {
				a.core.rev.Get()
				selectedProfileID := profileIDField.Get()
				return a.core.state.Phase == "running" && a.core.profileID != "" && selectedProfileID != "" && selectedProfileID != a.core.profileID
			})
			pidText := ui.NewMemo(func() string {
				a.core.rev.Get()
				if a.core.state.PID > 0 {
					return fmt.Sprint(a.core.state.PID)
				}
				return ""
			})
			apiURLText := ui.NewMemo(func() string {
				a.core.rev.Get()
				return a.core.state.URL
			})
			a.lineDyn(locales.In(a.language()).Version(), versionText.Get)
			a.lineDyn(locales.In(a.language()).RunningProfile(), runningProfileText.Get)
			ui.Show(profileMismatch.Get, func() {
				a.label(locales.In(a.language()).AnotherProfileIsSelectedTheRunningCoreIsUnchangedUntilTheNextStart())
			})
			a.lineDyn("PID", pidText.Get)
			a.lineDyn("API", apiURLText.Get)
			ui.Show(func() bool {
				a.core.rev.Get()
				return a.core.state.Error != ""
			}, func() {
				ui.Text(func() string {
					a.core.rev.Get()
					return a.core.state.Error
				}).Style(s.TextColor(s.Palette.Danger), s.FontSize(12)).Selectable()
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
				transitionedPrimaryButton(locales.In(a.language()).Start()).Disabled(func() bool {
					a.busyRev.Get()
					a.core.rev.Get()
					return a.busy["core-start"] || a.busy["core-stop"] || a.busy["remote-profile-restart"] || a.busy["cpu-core-detection"] || a.core.state.Phase == "running" || a.closing.Get()
				}).OnClick(func() { a.startCore(false) })
				transitionedButton(locales.In(a.language()).Stop()).Disabled(func() bool {
					a.busyRev.Get()
					a.core.rev.Get()
					return a.busy["core-stop"] || a.core.state.Phase == "stopped" || a.core.state.Phase == ""
				}).OnClick(a.stopCore)
			})
			a.label(locales.In(a.language()).OnlyChildProcessesStartedHereAreManagedQuitStopsTheCoreHidingKeepsItRunning())
		})

		a.coreManagementCard()

		ui.Show(func() bool {
			a.core.rev.Get()
			return a.core.state.Output != ""
		}, func() {
			a.card(locales.In(a.language()).Logs(), func() {
				ui.ScrollView().Key("core-output-scroll").Style(s.Width(s.Fill), s.MaxHeight(240)).Children(func() {
					ui.Text(func() string {
						a.core.rev.Get()
						return a.core.state.Output
					}).Style(s.Width(s.Fill), s.Font("monospace"), s.FontSize(11)).Selectable()
				})
			})
		})
	})
}

func (a *App) coreDownloadProgress() {
	ui.ProgressBar(func() float64 {
		a.core.rev.Get()
		if a.core.downloadTotal > 0 {
			return float64(a.core.downloadDone) / float64(a.core.downloadTotal)
		}
		return -1
	}).Style(s.Width(s.Fill))
	a.labelDyn(func() string {
		a.core.rev.Get()
		return fmt.Sprintf("%d / %d bytes", a.core.downloadDone, a.core.downloadTotal)
	})
	transitionedButton(locales.In(a.language()).CancelDownload()).OnClick(func() {
		if cancel := a.jobs["install"]; cancel != nil {
			cancel()
		}
	})
}

func (a *App) corePhase() string {
	switch a.core.state.Phase {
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
	include := a.core.releaseChannel == "prerelease"
	a.do("releases", func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		var err error
		releases, err = core.Releases(ctx, include)
		return err
	}, func() {
		a.core.releases = releases
		a.core.releaseChoice.Set("")
		a.touchCore()
	})
}

func (a *App) installCore() {
	var selected core.Release
	found := false
	choice := a.core.releaseChoice.Peek()
	for _, r := range a.core.releases {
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
	a.core.downloadDone = 0
	a.core.downloadTotal = selected.Size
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
			a.post(func() { a.core.downloadDone = done; a.core.downloadTotal = total; a.touchCore() })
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
			a.core.externalBinary.Set(paths[0])
		}
	})
}

func (a *App) inspectCore() {
	path := tidy(a.core.externalBinary.Peek())
	var installed core.Installed
	a.do("inspect", func(ctx context.Context) error { var err error; installed, err = core.Inspect(ctx, path); return err }, func() {
		a.settings.Update(func(st *storage.Settings) { st.CorePath = installed.Path })
		a.saveSettings()
	})
}

func (a *App) openProfileDraft(d *profileDraft) {
	a.profile.draft = d
	a.touchCore()
	a.profile.open.Set(true)
}

func (a *App) clearProfileDraft() {
	a.profile.draft = nil
	a.touchCore()
	a.profile.open.Set(false)
}

func (a *App) editProfile(p core.Profile) {
	var content string
	a.do("read-profile", func(context.Context) error { var err error; content, err = core.ReadProfile(p); return err }, func() {
		d := newProfileDraft(p.Type)
		d.id = p.ID
		d.name.Set(p.Name)
		d.remoteURL.Set(p.RemoteURL)
		d.autoUpdate.Set(p.AutoUpdate)
		interval := p.AutoUpdateInterval
		if interval <= 0 {
			interval = defaultRemoteUpdateMinutes
		}
		d.autoUpdateInterval.Set(strconv.Itoa(interval))
		d.lastUpdated = p.LastUpdated
		d.content.Set(content)
		a.openProfileDraft(d)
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
	d := newProfileDraft("local")
	d.name.Set(locales.In(a.language()).ImportProfile())
	d.content.Set(text)
	d.dirty = true
	a.openProfileDraft(d)
}

func (a *App) closeProfile() {
	if a.busy["save-profile"] {
		return
	}
	if a.profile.draft != nil && a.profile.draft.dirty {
		a.confirmWithButton(locales.In(a.language()).UnsavedChanges(), locales.In(a.language()).YouHaveUnsavedChangesDoYouWantToDiscardThem(), locales.In(a.language()).Discard(), func() {
			a.clearProfileDraft()
		})
	} else {
		a.clearProfileDraft()
	}
}

func (a *App) profileForm() {
	size := ui.Current().Size()
	ui.Watch(a.profile.open.Get, func(open, prev bool) {
		if prev && !open {
			if a.busy["save-profile"] {
				a.profile.open.Set(true)
			} else if a.profile.draft != nil && a.profile.draft.dirty {
				a.profile.open.Set(true)
				a.closeProfile()
			} else {
				a.profile.draft = nil
			}
		}
	})

	ui.DialogBase(a.profile.open, func(back, panel ui.Element) {
		d := a.profile.draft
		if d == nil {
			return
		}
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
		if d.typ != "remote" {
			panelAttrs = append(panelAttrs, s.Height(func() s.Length { return s.Px(min(700, size.Get().Height-32)) }))
		}
		panel.Style(panelAttrs...)

		nameLabel := locales.In(a.language()).Name()
		if d.typ == "remote" {
			nameLabel = locales.In(a.language()).LocalDisplayName()
		}
		saveBusy := func() bool {
			a.busyRev.Get()
			return a.busy["save-profile"]
		}

		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			title := locales.In(a.language()).EditContent()
			if d.typ == "remote" {
				title = locales.In(a.language()).EditProfile()
			}
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.Grow(1))
			a.iconButton("close-editor", locales.In(a.language()).Close(), "×", a.closeProfile)
		})

		if d.typ == "remote" {
			a.field(nameLabel, func() {
				ui.TextInput(d.name).Placeholder(locales.In(a.language()).DefaultsToTheURLHostnameWhenEmpty()).Key("profile-name").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Name()).OnChange(func() {
					d.dirty = true
				})
			})
			urlLabel := locales.In(a.language()).RemoteProfileURL()
			a.field(urlLabel, func() {
				ui.TextInput(d.remoteURL).Placeholder("https://example.com/config.json").Key("profile-remote-url").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Url()).OnChange(func() {
					d.dirty = true
				})
			})
			transitionedCheckbox(d.autoUpdate, locales.In(a.language()).AutoUpdate()).OnChange(func() {
				d.dirty = true
			})
			a.field(locales.In(a.language()).AutoUpdateInterval(), func() {
				ui.TextInput(d.autoUpdateInterval).Placeholder(locales.In(a.language()).InMinutes()).Key("profile-update-interval").Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["save-profile"] || !d.autoUpdate.Get()
				}).Style(s.Width(s.Fill)).OnChange(func() {
					d.dirty = true
				})
			})
			if !d.lastUpdated.IsZero() {
				a.line(locales.In(a.language()).LastUpdated(), d.lastUpdated.Format("2006-01-02 15:04"))
			}
		} else {
			ui.TextInput(d.name).Key("profile-name").Disabled(saveBusy).Style(s.Width(s.Fill)).Label(nameLabel).OnChange(func() {
				d.dirty = true
			})
			ui.TextArea(d.content).Key("profile-content-"+d.id).Disabled(saveBusy).Style(s.Font("monospace"), s.FontSize(12), s.Grow(1), s.Width(s.Fill)).Label(locales.In(a.language()).Configuration()).OnChange(func() {
				d.dirty = true
			})
			a.label(locales.In(a.language()).ConfigurationMayAffectTUNDNSRoutingAndListeners())
		}

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			if d.typ != "remote" {
				corePathField := a.settings.Field(func(st *storage.Settings) *string { return &st.CorePath })
				transitionedButton(locales.In(a.language()).CheckConfiguration()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["check-profile"] || corePathField.Get() == ""
				}).OnClick(a.checkProfile)
			}
			ui.Spacer()
			transitionedButton(locales.In(a.language()).Cancel()).OnClick(a.closeProfile)
			saveAction := a.saveProfile
			if d.typ == "remote" {
				saveAction = a.saveRemoteProfile
			}
			transitionedPrimaryButton(locales.In(a.language()).Save()).Disabled(saveBusy).OnClick(saveAction)
		})
	})
}

func (a *App) saveProfile() {
	d := a.profile.draft
	if d == nil {
		return
	}
	id, name, text := d.id, tidy(d.name.Peek()), d.content.Peek()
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
		a.clearProfileDraft()
		a.settings.Update(func(st *storage.Settings) { st.ProfileID = profile.ID })
		a.saveSettings()
		a.refreshLocal()
	})
}

func (a *App) checkProfile() {
	d := a.profile.draft
	if d == nil {
		return
	}
	binary, text := a.settings.Peek().CorePath, d.content.Peek()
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
