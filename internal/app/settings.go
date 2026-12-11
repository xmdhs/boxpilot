package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) settingsView() {
	themeField := a.settings.Field(func(s *storage.Settings) *string { return &s.Theme })
	accentField := a.settings.Field(func(s *storage.Settings) *string { return &s.Accent })
	langField := a.settings.Field(func(s *storage.Settings) *string { return &s.Language })
	trayEnabledField := a.settings.Field(func(s *storage.Settings) *bool { return &s.TrayEnabled })
	minToTrayField := a.settings.Field(func(s *storage.Settings) *bool { return &s.MinimizeToTray })
	closeToTrayField := a.settings.Field(func(s *storage.Settings) *bool { return &s.CloseToTray })
	openAtLoginField := a.settings.Field(func(s *storage.Settings) *bool { return &s.OpenAtLogin })
	serversField := a.settings.Field(func(s *storage.Settings) *[]storage.Server { return &s.Servers })

	a.pageTitle(locales.In(a.language()).Settings(), nil)
	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(18)).Children(func() {
			a.card(locales.In(a.language()).Appearance(), func() {
				a.setting(locales.In(a.language()).Theme(), "", func() {
					themeValues := []string{"auto", "light", "dark"}
					themeOptions := []string{locales.In(a.language()).System(), locales.In(a.language()).Light(), locales.In(a.language()).Dark()}
					themeLabel := func(theme string) string {
						for i, value := range themeValues {
							if theme == value {
								return themeOptions[i]
							}
						}
						return themeOptions[0]
					}
					themeOption := ui.NewSignal(themeLabel(themeField.Peek()))
					ui.Watch(func() string {
						return themeLabel(themeField.Get())
					}, func(v, _ string) { themeOption.Set(v) })
					transitionedSelect(themeOption, themeOptions).Style(style.Width(150)).Label(locales.In(a.language()).Theme()).OnChange(func() {
						selected := themeOption.Peek()
						for i, option := range themeOptions {
							if selected == option {
								val := themeValues[i]
								a.settings.Update(func(s *storage.Settings) { s.Theme = val })
								if a.win != nil {
									a.applyAppearance()
								}
								a.saveSettings()
								break
							}
						}
					})
				})
				accentValues := []string{"default", "blue", "purple", "pink", "red", "orange", "yellow", "green", "graphite", "custom"}
				accentOptions := []string{
					locales.In(a.language()).Default(), locales.In(a.language()).Blue(), locales.In(a.language()).Purple(), locales.In(a.language()).Pink(),
					locales.In(a.language()).Red(), locales.In(a.language()).Orange(), locales.In(a.language()).Yellow(), locales.In(a.language()).Green(),
					locales.In(a.language()).Graphite(), locales.In(a.language()).CustomColor(),
				}
				accentLabel := func(accentValue string) string {
					if strings.HasPrefix(accentValue, "#") {
						accentValue = "custom"
					}
					if !includes(accentValues, accentValue) {
						accentValue = "default"
					}
					for i, value := range accentValues {
						if value == accentValue {
							return accentOptions[i]
						}
					}
					return accentOptions[0]
				}
				a.setting(locales.In(a.language()).CustomColor(), "", func() {
					accentOption := ui.NewSignal(accentLabel(accentField.Peek()))
					ui.Watch(func() string {
						return accentLabel(accentField.Get())
					}, func(v, _ string) { accentOption.Set(v) })
					transitionedSelect(accentOption, accentOptions).Style(style.Width(150)).Label(locales.In(a.language()).CustomColor()).OnChange(func() {
						selected := accentOption.Peek()
						for i, option := range accentOptions {
							if selected == option {
								accentValue := accentValues[i]
								if accentValue == "custom" {
									a.customAccent = "#007aff"
									accentValue = a.customAccent
								}
								a.settings.Update(func(s *storage.Settings) { s.Accent = accentValue })
								a.saveSettings()
								break
							}
						}
					})
				})
				ui.Show(func() bool {
					return strings.HasPrefix(accentField.Get(), "#")
				}, func() {
					color := ui.NewSignal(style.Hex(accentField.Peek()))
					ui.Watch(func() style.Color {
						return style.Hex(accentField.Get())
					}, func(v, _ style.Color) { color.Set(v) })
					ui.ColorPicker(color).Label(locales.In(a.language()).CustomColor()).OnChange(func() {
						c := color.Peek()
						hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
						a.settings.Update(func(s *storage.Settings) { s.Accent = hex })
						a.saveSettings()
					})
				})
				a.setting(locales.In(a.language()).Language(), "", func() {
					languageValues := mygo.App.Languages()
					languageOptions := make([]string, len(languageValues))
					for i, tag := range languageValues {
						languageOptions[i] = i18n.Autonym(tag)
					}
					currentLanguageOption := func() string {
						for i, tag := range languageValues {
							if tag == a.language() {
								return languageOptions[i]
							}
						}
						return ""
					}
					languageOption := ui.NewSignal(currentLanguageOption())
					ui.Watch(func() string {
						langField.Get()
						return currentLanguageOption()
					}, func(v, _ string) { languageOption.Set(v) })
					transitionedSelect(languageOption, languageOptions).Style(style.Width(150)).Label(locales.In(a.language()).Language()).OnChange(func() {
						selected := languageOption.Peek()
						for i, option := range languageOptions {
							if selected == option {
								a.setLanguage(languageValues[i])
								a.saveSettings()
								if activeID := a.settings.Peek().ActiveID; activeID != "" {
									a.activate(activeID)
								}
								break
							}
						}
					})
				})
			})
			a.card(locales.In(a.language()).App(), func() {
				a.setting(locales.In(a.language()).EnableTray(), "", func() {
					trayEnabled := ui.NewSignal(trayEnabledField.Peek())
					ui.Watch(trayEnabledField.Get, func(v, _ bool) { trayEnabled.Set(v) })
					transitionedSwitch(trayEnabled, "").Label(locales.In(a.language()).EnableTray()).OnChange(func() {
						next := trayEnabled.Peek()
						a.settings.Update(func(s *storage.Settings) { s.TrayEnabled = next })
						a.configureTray()
						a.saveSettings()
					})
				})
				a.setting(locales.In(a.language()).MinimizeToTray(), "", func() {
					minToTray := ui.NewSignal(minToTrayField.Peek())
					ui.Watch(minToTrayField.Get, func(v, _ bool) { minToTray.Set(v) })
					transitionedSwitch(minToTray, "").Label(locales.In(a.language()).MinimizeToTray()).OnChange(func() {
						next := minToTray.Peek()
						a.settings.Update(func(s *storage.Settings) { s.MinimizeToTray = next })
						a.configureTray()
						a.saveSettings()
					})
				})
				a.setting(locales.In(a.language()).KeepTrayInBackground(), "", func() {
					closeToTray := ui.NewSignal(closeToTrayField.Peek())
					ui.Watch(closeToTrayField.Get, func(v, _ bool) { closeToTray.Set(v) })
					transitionedSwitch(closeToTray, "").Label(locales.In(a.language()).KeepTrayInBackground()).OnChange(func() {
						next := closeToTray.Peek()
						a.settings.Update(func(s *storage.Settings) { s.CloseToTray = next })
						a.configureTray()
						a.saveSettings()
					})
				})
				a.setting(locales.In(a.language()).OpenAtLogin(), "", func() {
					enabled := ui.NewSignal(openAtLoginField.Peek())
					ui.Watch(openAtLoginField.Get, func(v, _ bool) { enabled.Set(v) })
					transitionedSwitch(enabled, "").Disabled(func() bool { a.busyRev.Get(); return a.busy["login"] }).Label(locales.In(a.language()).OpenAtLogin()).OnChange(func() {
						next := enabled.Peek()
						a.do("login", func(context.Context) error { return mygo.App.SetOpenAtLogin(next) }, func() {
							a.settings.Update(func(s *storage.Settings) { s.OpenAtLogin = next })
							a.saveSettings()
						})
					})
				})
			})
			a.card(locales.In(a.language()).Servers(), func() {
				ui.ForStore(serversField, func(s storage.Server) string { return s.ID }, func(srv *ui.Store[storage.Server]) {
					id := srv.Peek().ID
					nameField := srv.Field(func(s *storage.Server) *string { return &s.Name })
					urlField := srv.Field(func(s *storage.Server) *string { return &s.URL })
					ui.Row().Key(id).Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(180), style.MaxWidth(style.Percent(100)), style.Gap(4)).Children(func() {
							ui.Text(nameField.Get).Style(style.Width(style.Fill))
							a.labelDyn(urlField.Get).Style(style.Width(style.Fill)).Selectable()
						})
						transitionedButton(locales.In(a.language()).Connect()).OnClick(func() { a.activate(id); a.page.Set("overview") })
						transitionedButton(locales.In(a.language()).EditServer()).OnClick(func() { a.editServer(id) })
					})
				})
				transitionedButton(locales.In(a.language()).NewServer()).OnClick(func() { a.editServer("") })
			})
			a.card(locales.In(a.language()).About(), func() {
				ui.Text("BoxPilot 0.1.0")
			})
		})
	})
}

func (a *App) editServer(id string) {
	a.serverFormRevision++
	revision := a.serverFormRevision
	a.serverLoading.Set(false)
	a.serverID.Set(id)
	a.serverName.Set("")
	a.serverURL.Set("http://127.0.0.1:9090")
	a.serverSecret.Set("")
	a.serverSecretRequired = false
	a.serverRemember.Set("session")
	a.serverHTTPConsent.Set(false)
	a.serverFileConsent.Set(false)
	for _, s := range a.settings.Peek().Servers {
		if s.ID == id {
			a.serverName.Set(s.Name)
			a.serverURL.Set(s.URL)
			a.serverRemember.Set(s.Remember)
			a.serverSecret.Set(a.secretCache[id])
			a.serverFileConsent.Set(s.Remember == "file")
			if a.serverSecret.Peek() == "" && s.Remember != "session" {
				server := s
				var secret string
				var loadErr error
				a.serverLoading.Set(true)
				a.do(fmt.Sprintf("edit-credential-%d", revision), func(context.Context) error {
					secret, loadErr = storage.LoadSecret(a.root, server.ID, server.Remember)
					return nil
				}, func() {
					if a.serverDialog.Peek() && a.serverID.Peek() == server.ID && a.serverFormRevision == revision {
						a.serverLoading.Set(false)
						if loadErr != nil {
							a.fail(loadErr)
							return
						}
						a.serverSecret.Set(secret)
						a.secretCache[server.ID] = secret
					}
				})
			}
		}
	}
	a.serverDialog.Set(true)
}

func (a *App) serverForm() {
	c := ui.Current()
	ui.DialogBase(a.serverDialog, func(back, panel ui.Element) {
		animateDialog(back, panel)
		back.Style(dialogBackdropStyle)
		panel.Style(
			style.Width(480),
			style.MaxWidth(style.Percent(94)),
			style.MaxHeight(func() style.Length {
				h := c.Size().Get().Height
				return style.Px(min(620, h*0.94))
			}),
			style.Padding(24),
			style.Radius(20),
			style.Background(colorCard),
			style.Gap(14),
		)
		ui.Text(func() string {
			if a.serverID.Get() != "" {
				return locales.In(a.language()).EditServer()
			}
			return locales.In(a.language()).NewServer()
		}).Style(style.FontSize(20), style.FontWeight(style.Bold), style.Width(style.Fill), style.NoShrink(true))
		// 标题和操作区不参与收缩，长文案只占用中间的滚动区域。
		ui.ScrollView().Key("server-form-fields").Style(
			style.MaxHeight(func() style.Length {
				h := c.Size().Get().Height
				return style.Px(max(0, min(400, h-200)))
			}),
			style.MinHeight(0),
			style.Width(style.Fill),
		).Label(locales.In(a.language()).ServerDetails()).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14), style.NoShrink(true)).Children(func() {
				a.field(locales.In(a.language()).Name(), func() {
					ui.TextInput(a.serverName).Style(style.Width(style.Fill)).Key("server-name").Label(locales.In(a.language()).Name())
				})
				a.field(locales.In(a.language()).Url(), func() {
					ui.TextInput(a.serverURL).Style(style.Width(style.Fill)).Key("server-url").Label(locales.In(a.language()).Url())
				})
				a.field(locales.In(a.language()).Secret(), func() {
					ui.TextInput(a.serverSecret).Password(true).Style(style.Width(style.Fill)).Key("server-secret").Disabled(a.serverLoading.Get).Label(locales.In(a.language()).Secret())
				})
				a.field(locales.In(a.language()).StorageMode(), func() {
					transitionedSelect(a.serverRemember, []string{"session", "keychain", "file"}).Style(style.Width(style.Fill)).Label(locales.In(a.language()).StorageMode())
				})
				a.label(locales.In(a.language()).SessionThisSessionKeychainSystemCredentialStoreFilePlaintext()).Style(style.Width(style.Fill))
				ui.Show(func() bool { return a.serverRemember.Get() == "file" }, func() {
					transitionedCheckbox(a.serverFileConsent, locales.In(a.language()).IConsentToPlaintextStorageInAPrivateLocalFile()).Style(style.Width(style.Fill))
				})
				ui.Show(func() bool { return insecureRemote(a.serverURL.Get()) }, func() {
					ui.Text(locales.In(a.language()).WarningHTTPMayExposeYourSecretToNetworkObservers()).Style(style.TextColor(colorBad), style.FontSize(12), style.Width(style.Fill))
					transitionedCheckbox(a.serverHTTPConsent, locales.In(a.language()).IUnderstandAndAllowThisPlaintextConnection()).Style(style.Width(style.Fill))
				})
			})
		})
		// 分成两行，避免小窗口内测试连接、删除与保存操作互相挤压。
		ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.NoShrink(true)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				ui.Show(func() bool { return a.serverID.Get() != "" }, func() {
					transitionedButton(locales.In(a.language()).Delete()).Style(style.TextColor(colorBad)).OnClick(func() {
						a.confirm(locales.In(a.language()).Delete(), a.serverName.Peek(), func() { a.deleteServer() })
					})
				})
				transitionedButton(locales.In(a.language()).TestConnection()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["probe"] || insecureRemote(a.serverURL.Get()) && !a.serverHTTPConsent.Get()
				}).OnClick(a.probeServer)
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				ui.Spacer()
				transitionedButton(locales.In(a.language()).Cancel()).OnClick(func() { a.serverDialog.Set(false) })
				transitionedPrimaryButton(locales.In(a.language()).Save()).Disabled(func() bool {
					a.busyRev.Get()
					return a.busy["save-server"] || a.serverLoading.Get() || a.storageBlocked.Get()
				}).OnClick(a.saveServer)
			})
		})
	})
}

func insecureRemote(address string) bool {
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

func (a *App) formServer() (api.Server, error) {
	address := tidy(a.serverURL.Peek())
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return api.Server{}, errors.New(locales.In(a.language()).EnterAValidHttpSAPIURLWithoutUserInfoQueryOrFragment())
	}
	if insecureRemote(address) && !a.serverHTTPConsent.Peek() {
		return api.Server{}, errors.New(locales.In(a.language()).ConfirmThePlaintextConnectionWarningFirst())
	}
	name := tidy(a.serverName.Peek())
	if name == "" {
		name = u.Host
	}
	return api.Server{ID: a.serverID.Peek(), Name: name, URL: strings.TrimRight(address, "/"), Secret: a.serverSecret.Peek()}, nil
}

func (a *App) probeServer() {
	server, err := a.formServer()
	if err != nil {
		a.fail(err)
		return
	}
	language := a.language()
	a.do("probe", func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		client, err := api.New(server, language)
		if err != nil {
			return err
		}
		defer client.Close()
		return client.Probe(ctx)
	}, nil)
}

func (a *App) saveServer() {
	if a.storageBlocked.Peek() || a.closing.Peek() {
		return
	}
	server, err := a.formServer()
	if err != nil {
		a.fail(err)
		return
	}
	mode := a.serverRemember.Peek()
	if mode == "file" && !a.serverFileConsent.Peek() {
		a.fail(errors.New(locales.In(a.language()).PlaintextCredentialStorageRequiresConsent()))
		return
	}
	if server.ID == "" {
		server.ID = storage.GenerateID()
	}
	oldMode := ""
	for _, s := range a.settings.Peek().Servers {
		if s.ID == server.ID {
			oldMode = s.Remember
		}
	}
	a.do("save-server", func(context.Context) error {
		if err := storage.SaveSecret(a.root, server.ID, server.Secret, mode); err != nil {
			return err
		}
		// 保留旧存储直到新的 Remember 设置真正落盘；退出丢弃回调也不丢旧密钥。
		return nil
	}, func() {
		a.secretCache[server.ID] = server.Secret
		entry := storage.Server{ID: server.ID, Name: server.Name, URL: server.URL, Remember: mode}
		a.settings.Update(func(st *storage.Settings) {
			next := append([]storage.Server(nil), st.Servers...)
			found := false
			for i, s := range next {
				if s.ID == entry.ID {
					next[i] = entry
					found = true
				}
			}
			if !found {
				next = append(next, entry)
			}
			st.Servers = next
		})
		a.serverDialog.Set(false)
		// 直到落盘及旧凭据清理完成前，禁止再次迁移到可能被清理的存储。
		a.busy["save-server"] = true
		a.touchBusy()
		snap := a.settings.Peek()
		snap.Servers = append([]storage.Server(nil), snap.Servers...)
		snap.Cards = append([]string(nil), snap.Cards...)
		snap.DisabledCards = append([]string(nil), snap.DisabledCards...)
		a.queueSettingsTransaction(snap, func() error {
			if oldMode != "" && oldMode != mode {
				if err := storage.DeleteSecret(a.root, server.ID, oldMode); err != nil {
					return localizedCauseError{message: locales.In(a.language()).CredentialsSavedCleanupFailure(err.Error()), cause: err}
				}
			}
			return nil
		}, func(error) {
			a.post(func() {
				delete(a.busy, "save-server")
				a.touchBusy()
			})
		})
		a.activate(server.ID)
		a.page.Set("overview")
	})
}

func (a *App) deleteServer() {
	if a.busy["save-server"] || a.storageBlocked.Peek() || a.closing.Peek() {
		return
	}
	id := a.serverID.Peek()
	mode := "session"
	for _, server := range a.settings.Peek().Servers {
		if server.ID == id {
			mode = server.Remember
			break
		}
	}
	a.do("delete-server", func(context.Context) error { return storage.DeleteSecret(a.root, id, mode) }, func() {
		wasActive := false
		a.settings.Update(func(st *storage.Settings) {
			var servers []storage.Server
			for _, s := range st.Servers {
				if s.ID != id {
					servers = append(servers, s)
				}
			}
			st.Servers = servers
			if st.ActiveID == id {
				st.ActiveID = localID
				wasActive = true
			}
		})
		delete(a.secretCache, id)
		a.serverDialog.Set(false)
		if wasActive {
			a.disconnect()
		}
		a.saveSettings()
	})
}
