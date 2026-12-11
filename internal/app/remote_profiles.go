package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

const defaultRemoteUpdateMinutes = 60

func (a *App) OpenURL(raw string) {
	mygo.RunOnMain(func() {
		if a.win == nil {
			a.pendingOpenURLs = append(a.pendingOpenURLs, raw)
			return
		}
		a.handleOpenURL(raw)
	})
}

func (a *App) handleOpenURL(raw string) {
	name, remoteURL, err := parseRemoteProfileImportLink(raw)
	if err != nil {
		if errors.Is(err, errMissingRemoteProfileURL) {
			a.fail(errors.New(locales.In(a.language()).RemoteProfileImportLinkMissingURL()))
		} else if !errors.Is(err, errUnsupportedOpenURL) {
			a.fail(err)
		}
		return
	}
	remote, err := core.ValidateRemoteURL(remoteURL)
	if err != nil {
		a.fail(err)
		return
	}
	if name == "" {
		name = remote.Host
	}
	message := locales.In(a.language()).RemoteProfileImportConfirmation(name, remote.Host)
	a.confirm(locales.In(a.language()).ImportRemoteProfile(), message, func() {
		a.newRemoteProfile(name, remoteURL)
	})
}

var errUnsupportedOpenURL = errors.New("unsupported URL")
var errMissingRemoteProfileURL = errors.New("remote profile import link has no URL")

func parseRemoteProfileImportLink(raw string) (name, remoteURL string, err error) {
	link, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("invalid sing-box import link: %w", err)
	}
	if link.Scheme != "sing-box" || link.Host != "import-remote-profile" {
		return "", "", errUnsupportedOpenURL
	}
	remoteURL = link.Query().Get("url")
	if strings.TrimSpace(remoteURL) == "" {
		return "", "", errMissingRemoteProfileURL
	}
	name = strings.TrimSpace(link.Fragment)
	return name, remoteURL, nil
}

func (a *App) newRemoteProfile(name, remoteURL string) {
	d := newProfileDraft("remote")
	d.name.Set(strings.TrimSpace(name))
	d.remoteURL.Set(remoteURL)
	d.autoUpdate.Set(true)
	d.autoUpdateInterval.Set(strconv.Itoa(defaultRemoteUpdateMinutes))
	a.openProfileDraft(d)
}

func (a *App) saveRemoteProfile() {
	d := a.profile.draft
	if d == nil {
		return
	}
	name := tidy(d.name.Peek())
	remoteURL := tidy(d.remoteURL.Peek())
	parsedURL, err := core.ValidateRemoteURL(remoteURL)
	if err != nil {
		a.fail(err)
		return
	}
	if name == "" {
		name = parsedURL.Host
	}
	interval, err := strconv.Atoi(strings.TrimSpace(d.autoUpdateInterval.Peek()))
	if err != nil || interval <= 0 {
		interval = defaultRemoteUpdateMinutes
	}
	if interval > 10080 {
		a.fail(errors.New(locales.In(a.language()).RemoteProfileUpdateIntervalTooLong()))
		return
	}
	metadata := core.Profile{
		ID: d.id, Name: name, Type: "remote", RemoteURL: parsedURL.String(),
		AutoUpdate: d.autoUpdate.Peek(), AutoUpdateInterval: interval,
	}
	var existing *core.Profile
	if metadata.ID != "" {
		for i := range a.core.profiles {
			if a.core.profiles[i].ID == metadata.ID && a.core.profiles[i].Type == "remote" {
				profile := a.core.profiles[i]
				existing = &profile
				break
			}
		}
		if existing == nil {
			a.fail(errors.New(locales.In(a.language()).RemoteProfileNoLongerExists()))
			return
		}
	}
	var saved core.Profile
	binary := a.settings.Peek().CorePath
	a.do("save-profile", func(ctx context.Context) error {
		candidate := metadata
		var content string
		if existing == nil {
			var fetchErr error
			content, fetchErr = core.FetchRemoteConfig(ctx, candidate.RemoteURL)
			if fetchErr != nil {
				return fetchErr
			}
			candidate.LastUpdated = time.Now()
		} else if existing.RemoteURL != candidate.RemoteURL {
			var fetchErr error
			content, fetchErr = core.FetchRemoteConfig(ctx, candidate.RemoteURL)
			if fetchErr != nil {
				return fetchErr
			}
			candidate.LastUpdated = time.Now()
		} else {
			var readErr error
			content, readErr = core.ReadProfile(*existing)
			if readErr != nil {
				return readErr
			}
			candidate.LastUpdated = existing.LastUpdated
		}
		if binary != "" && (existing == nil || existing.RemoteURL != candidate.RemoteURL) {
			if err := core.ValidateConfigContent(ctx, binary, content, true); err != nil {
				return err
			}
		}
		var saveErr error
		saved, saveErr = core.SaveProfileWithMetadata(a.root, candidate, name, content)
		return saveErr
	}, func() {
		a.clearProfileDraft()
		a.settings.Update(func(st *storage.Settings) { st.ProfileID = saved.ID })
		a.saveSettings()
		a.refreshLocal()
	})
}

func (a *App) updateRemoteProfile(profile core.Profile) {
	if a.busy["remote-profile-restart"] {
		return
	}
	key := "remote-update-" + profile.ID
	binary := a.settings.Peek().CorePath
	var update *core.RemoteProfileUpdate
	a.do(key, func(ctx context.Context) error {
		content, err := core.FetchRemoteConfig(ctx, profile.RemoteURL)
		if err != nil {
			return err
		}
		update, err = core.PrepareRemoteProfileUpdate(a.root, profile, content, time.Now())
		if err != nil {
			return err
		}
		if binary != "" && update.Changed() {
			return update.Validate(ctx, binary, true)
		}
		return nil
	}, func() {
		manager := a.manager
		allowAPIReplace := a.core.apiReplace
		restart := update.Changed() && manager != nil && a.core.profileID == profile.ID && a.core.state.Phase == "running"
		jobKey := key
		if restart {
			if a.busy["remote-profile-restart"] || a.busy["core-start"] || a.busy["core-stop"] {
				a.fail(errors.New(locales.In(a.language()).TheCoreIsChangingStateThisUpdateHasNotBeenApplied()))
				return
			}
			jobKey = "remote-profile-restart"
		}
		cpuSetIDs, validCPUChoice := a.selectedCPUSetIDs()
		if restart && !validCPUChoice {
			a.fail(errors.New(locales.In(a.language()).TheSelectedCPUCoreTypeIsNoLongerAvailable()))
			return
		}
		var updated core.Profile
		a.do(jobKey, func(ctx context.Context) error {
			var err error
			if restart {
				updated, err = update.Restart(ctx, manager, binary, allowAPIReplace, cpuSetIDs)
			} else if err = ctx.Err(); err == nil {
				updated, err = update.Commit()
			}
			return err
		}, func() {
			for i := range a.core.profiles {
				p := a.core.profiles[i]
				if p.ID == profile.ID && p.Name == profile.Name && p.RemoteURL == profile.RemoteURL && p.AutoUpdate == profile.AutoUpdate && p.AutoUpdateInterval == profile.AutoUpdateInterval && p.LastUpdated.Equal(profile.LastUpdated) {
					a.core.profiles[i] = updated
					break
				}
			}
		})
	})
}

func (a *App) updateDueRemoteProfiles() {
	now := time.Now()
	for _, profile := range a.core.profiles {
		if profile.Type != "remote" || !profile.AutoUpdate || a.busy["remote-update-"+profile.ID] {
			continue
		}
		interval := profile.AutoUpdateInterval
		if interval <= 0 {
			interval = defaultRemoteUpdateMinutes
		}
		if profile.LastUpdated.IsZero() || now.Sub(profile.LastUpdated) >= time.Duration(interval)*time.Minute {
			a.updateRemoteProfile(profile)
		}
	}
}

func (a *App) runRemoteUpdateScheduler() {
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-a.life.Done():
				return
			case <-ticker.C:
				a.post(a.updateDueRemoteProfiles)
			}
		}
	}()
}
