package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) tools() {
	pageHeader(func() {
		a.pageTitle(locales.In(a.language()).Tools(), nil)
		ui.Row().Style(s.Gap(10)).Children(func() {
			transitionedButton(locales.In(a.language()).NetworkQuality()).OnClick(func() { a.toolState.mode.Set("quality") })
			transitionedButton(locales.In(a.language()).StunTest()).OnClick(func() { a.toolState.mode.Set("stun") })
		})
	})

	runtimeValues := []string{"20", "30", "60"}
	runtimeOptions := []string{
		locales.In(a.language()).DurationSeconds("20"),
		locales.In(a.language()).DurationSeconds("30"),
		locales.In(a.language()).DurationSeconds("60"),
	}
	runtimeOption := ui.NewSignal(runtimeOptions[0])
	ui.Watch(func() string {
		a.toolState.rev.Get()
		for i, value := range runtimeValues {
			if value == a.toolState.runtime {
				return runtimeOptions[i]
			}
		}
		return runtimeOptions[0]
	}, func(v, _ string) {
		runtimeOption.Set(v)
	})

	outboundsField := a.snapshot.Field(func(sn *api.Snapshot) *[]*daemon.GroupItem { return &sn.Outbounds })
	outboundOptionsFn := func(outbounds []*daemon.GroupItem) ([]string, []string) {
		values := []string{""}
		options := []string{locales.In(a.language()).Default()}
		for _, item := range outbounds {
			values = append(values, item.GetTag())
			options = append(options, item.GetTag())
		}
		return values, options
	}
	outboundOption := ui.NewSignal(locales.In(a.language()).Default())
	ui.Watch(func() string {
		a.toolState.rev.Get()
		values, options := outboundOptionsFn(outboundsField.Get())
		for i, value := range values {
			if value == a.toolState.outbound {
				return options[i]
			}
		}
		return options[0]
	}, func(v, _ string) {
		outboundOption.Set(v)
	})

	pageScroll(16, false, func() {
		a.card(locales.In(a.language()).TestConfiguration(), func() {
			ui.Show(func() bool { return a.toolState.mode.Get() == "quality" }, func() {
				a.field(locales.In(a.language()).ConfigurationURL(), func() {
					ui.TextInput(a.toolState.url).Key("quality-url").Style(s.Width(s.Fill)).Label(locales.In(a.language()).ConfigurationURL())
				})
				ui.Row().Style(s.Gap(16), s.Wrap(true)).Children(func() {
					a.field(locales.In(a.language()).MaxRuntime(), func() {
						transitionedSelect(runtimeOption, runtimeOptions).Style(s.Width(100)).OnChange(func() {
							selected := runtimeOption.Peek()
							for i, option := range runtimeOptions {
								if selected == option {
									a.toolState.runtime = runtimeValues[i]
									a.touchTools()
									break
								}
							}
						})
					})
					transitionedCheckbox(a.toolState.serial, locales.In(a.language()).Serial())
					transitionedCheckbox(a.toolState.http3, "HTTP/3")
				})
			}, func() {
				a.field(locales.In(a.language()).Server(), func() {
					ui.TextInput(a.toolState.server).Key("stun-server").Style(s.Width(s.Fill)).Label(locales.In(a.language()).Server())
				})
			})

			a.field(locales.In(a.language()).Outbound(), func() {
				transitionedSelect(outboundOption, func() []string {
					_, options := outboundOptionsFn(outboundsField.Get())
					return options
				}).Style(s.Width(s.Fill)).Label(locales.In(a.language()).Outbound()).OnChange(func() {
					selected := outboundOption.Peek()
					values, options := outboundOptionsFn(a.snapshot.Peek().Outbounds)
					for i, option := range options {
						if selected == option {
							a.toolState.outbound = values[i]
							a.touchTools()
							break
						}
					}
				})
			})

			ui.Row().Style(s.Gap(10)).Children(func() {
				transitionedPrimaryButton(locales.In(a.language()).StartTest()).Disabled(func() bool {
					a.busyRev.Get()
					return !a.connected.Get() || a.busy["tool"]
				}).OnClick(a.startTool)
				transitionedButton(locales.In(a.language()).CancelTest()).Disabled(func() bool {
					a.busyRev.Get()
					return !a.busy["tool"]
				}).OnClick(func() {
					if cancel := a.jobs["tool"]; cancel != nil {
						cancel()
					}
				})
				ui.Show(func() bool {
					a.busyRev.Get()
					return a.busy["tool"]
				}, func() {
					ui.Spinner()
				})
			})
		})

		ui.Show(func() bool {
			a.toolState.rev.Get()
			return a.toolState.err != ""
		}, func() {
			ui.Text(func() string {
				a.toolState.rev.Get()
				return a.toolState.err
			}).Style(s.TextColor(s.Palette.Danger)).Selectable()
		})

		ui.Show(func() bool {
			a.toolState.rev.Get()
			return a.toolState.mode.Get() == "quality" && a.toolState.quality != nil
		}, func() {
			a.card(locales.In(a.language()).Results(), func() {
				ui.Dynamic(func() {
					a.toolState.rev.Get()
					p := a.toolState.quality
					if p == nil {
						return
					}
					a.line(locales.In(a.language()).IdleLatency(), fmt.Sprintf("%d ms", p.GetIdleLatencyMs()))
					a.line(locales.In(a.language()).Download(), humanRate(p.GetDownloadCapacity()))
					a.line(locales.In(a.language()).Upload(), humanRate(p.GetUploadCapacity()))
					a.line(locales.In(a.language()).DownloadRPM(), fmt.Sprint(p.GetDownloadRPM()))
					a.line(locales.In(a.language()).UploadRPM(), fmt.Sprint(p.GetUploadRPM()))
					a.line(locales.In(a.language()).Elapsed(), fmt.Sprintf("%.1f s", float64(p.GetElapsedMs())/1000))
					if p.GetError() != "" {
						ui.Text(p.GetError()).Style(s.TextColor(s.Palette.Danger))
					}
				})
			})
		})

		ui.Show(func() bool {
			a.toolState.rev.Get()
			return a.toolState.mode.Get() == "stun" && a.toolState.stun != nil
		}, func() {
			a.card(locales.In(a.language()).Results(), func() {
				ui.Dynamic(func() {
					a.toolState.rev.Get()
					p := a.toolState.stun
					if p == nil {
						return
					}
					a.line(locales.In(a.language()).ExternalAddress(), p.GetExternalAddr())
					a.line(locales.In(a.language()).Latency(), fmt.Sprintf("%d ms", p.GetLatencyMs()))
					a.line(locales.In(a.language()).NatMapping(), natName(p.GetNatMapping()))
					a.line(locales.In(a.language()).NatFiltering(), natFilter(p.GetNatFiltering()))
					if !p.GetNatTypeSupported() {
						a.line(locales.In(a.language()).NatTypeDetection(), locales.In(a.language()).NotSupportedByServer())
					}
					if p.GetError() != "" {
						ui.Text(p.GetError()).Style(s.TextColor(s.Palette.Danger))
					}
				})
			})
		})
	})
}

func (a *App) startTool() {
	client := a.client
	if client == nil {
		return
	}
	generation := a.generation
	kind := a.toolState.mode.Peek()
	requestURL, server, outbound := a.toolState.url.Peek(), a.toolState.server.Peek(), a.toolState.outbound
	serial, http3 := a.toolState.serial.Peek(), a.toolState.http3.Peek()
	runtime, _ := strconv.Atoi(a.toolState.runtime)
	a.toolState.quality = nil
	a.toolState.stun = nil
	a.toolState.err = ""
	a.touchTools()
	a.do("tool", func(ctx context.Context) error {
		var err error
		if kind == "quality" {
			err = client.NetworkQuality(ctx, &daemon.NetworkQualityTestRequest{ConfigURL: requestURL, OutboundTag: outbound, Serial: serial, Http3: http3, MaxRuntimeSeconds: int32(runtime)}, func(p *daemon.NetworkQualityTestProgress) {
				a.post(func() {
					if a.generation == generation {
						a.toolState.quality = p
						a.touchTools()
					}
				})
			})
		} else {
			err = client.STUN(ctx, &daemon.STUNTestRequest{Server: server, OutboundTag: outbound}, func(p *daemon.STUNTestProgress) {
				a.post(func() {
					if a.generation == generation {
						a.toolState.stun = p
						a.touchTools()
					}
				})
			})
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			a.post(func() {
				if a.generation == generation {
					a.toolState.err = err.Error()
					a.touchTools()
				}
			})
		}
		return nil
	}, nil)
}

func natName(n int32) string {
	switch n {
	case 2:
		return "Endpoint Independent"
	case 3:
		return "Address Dependent"
	case 4:
		return "Address and Port Dependent"
	}
	return "Unknown"
}

func natFilter(n int32) string {
	switch n {
	case 1:
		return "Endpoint Independent"
	case 2:
		return "Address Dependent"
	case 3:
		return "Address and Port Dependent"
	}
	return "Unknown"
}
