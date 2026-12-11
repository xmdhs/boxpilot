package app

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/model"
	"github.com/xmdhs/boxpilot/locales"
)

func (a *App) filterLogs(entries []model.LogEntry, paused bool, query, level string) []model.LogEntry {
	if paused {
		entries = a.logState.frozen
	}
	result := make([]model.LogEntry, 0, len(entries))
	q := strings.ToLower(query)
	for _, e := range entries {
		if level != "all" && e.Level.String() != level {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(plainLog(e.Message)), q) {
			continue
		}
		result = append(result, e)
	}
	return result
}

func (a *App) visibleLogs() []model.LogEntry {
	return a.filterLogs(a.snapshot.Peek().Logs, a.logState.paused.Peek(), a.logState.query.Peek(), a.logState.level.Peek())
}

func (a *App) logs() {
	c := ui.Current()
	var logList *ui.ListElement[model.LogEntry, uint64]

	all := locales.In(a.language()).All()
	levelOption := ui.NewSignal(all)
	ui.Watch(func() string {
		lv := a.logState.level.Get()
		if lv == "all" || lv == "" {
			return all
		}
		return lv
	}, func(v, _ string) {
		levelOption.Set(v)
	})

	pageHeader(func() {
		a.pageTitle(locales.In(a.language()).Logs(), func() {
			transitionedButton(func() string {
				if a.logState.paused.Get() {
					return locales.In(a.language()).ResumeUpdates()
				}
				return locales.In(a.language()).PauseUpdates()
			}).OnClick(func() {
				next := !a.logState.paused.Peek()
				if next {
					a.logState.frozen = append([]model.LogEntry(nil), a.snapshot.Peek().Logs...)
				} else {
					a.logState.frozen = nil
				}
				a.logState.paused.Set(next)
				if !next && logList != nil {
					logList.ScrollToEnd()
				}
			})
			transitionedButton(locales.In(a.language()).CopyLogs()).OnClick(func() {
				var b strings.Builder
				for _, e := range a.visibleLogs() {
					b.WriteString(a.redactSensitive(plainLog(e.Message)))
					b.WriteByte('\n')
				}
				c.WriteClipboardThen(b.String(), func(err error) {
					if err != nil {
						a.fail(err)
						return
					}
				})
			})
			transitionedButton(locales.In(a.language()).ClearLogs()).Disabled(func() bool {
				return !a.connected.Get()
			}).OnClick(func() {
				a.confirm(locales.In(a.language()).ClearLogs(), "", func() {
					a.rpc("clear-logs", func(ctx context.Context, client *api.Client) error { return client.ClearLogs(ctx) })
				})
			})
		})

		ui.Show(a.logState.paused.Get, func() {
			a.label(locales.In(a.language()).UpdatesArePausedThisIsAFrozenSnapshotResumeToSeeTheLatestLogs())
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			ui.SearchField(a.logState.query).Key("log-query").Style(style.Grow(1), style.MinWidth(0)).Label(locales.In(a.language()).Search())
			ui.Select(levelOption, []string{all, "PANIC", "FATAL", "ERROR", "WARN", "INFO", "DEBUG", "TRACE"}).Key("log-level").Style(style.Width(110), style.NoShrink(true)).Label(locales.In(a.language()).LogLevel()).OnChange(func() {
				selected := levelOption.Peek()
				if selected == all {
					a.logState.level.Set("all")
				} else {
					a.logState.level.Set(selected)
				}
			})
		})

		a.unsupported("logs")
	})

	logsField := a.snapshot.Field(func(sn *api.Snapshot) *[]model.LogEntry { return &sn.Logs })
	entries := ui.NewMemoFunc(func() []model.LogEntry {
		paused := a.logState.paused.Get()
		var src []model.LogEntry
		if !paused {
			src = logsField.Get()
		}
		return a.filterLogs(src, paused, a.logState.query.Get(), a.logState.level.Get())
	}, nil)

	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Padding(0, pagePadding, pagePadding, pagePadding), style.Gap(12)).Children(func() {
		logList = ui.List(entries, func(e model.LogEntry) uint64 {
			return e.ID
		}, func(entry model.LogEntry, _ ui.ListRow) {
			color := style.Palette.TextMuted
			if entry.Level <= 2 {
				color = style.Palette.Danger
			} else if entry.Level == 3 {
				color = style.Palette.Warning
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Padding(5, 16, 5, 12), style.Align(style.Start)).Children(func() {
				ui.Text(entry.Level.String()).Style(style.Font("monospace"), style.FontSize(10), style.Width(48), style.TextColor(color))
				ui.Spans(func() []ui.Span {
					return a.logSpans(a.redactSensitive(entry.Message), a.logState.query.Get())
				}).Style(style.Font("monospace"), style.FontSize(12), style.Grow(1)).Selectable()
			})
		}).FollowEnd().Style(style.Grow(1), style.Width(style.Fill), style.Background(colorCard), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(12))
		logList.Key("log-list")

		ui.Show(func() bool { return len(entries.Get()) == 0 }, func() {
			a.label(locales.In(a.language()).EmptyLogs())
		})
	})
}

type ansiRun struct {
	text  string
	color style.Color
	bold  bool
}

// 只解释 SGR 样式；丢弃 OSC/其他终端控制，不把服务端文本变成可执行链接。
func parseLog(text string, defaultColor style.Color) []ansiRun {
	color := defaultColor
	bold := false
	var runs []ansiRun
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			runs = append(runs, ansiRun{b.String(), color, bold})
			b.Reset()
		}
	}
	for i := 0; i < len(text); {
		if text[i] == 0x1b {
			flush()
			i++
			if i >= len(text) {
				break
			}
			if text[i] == '[' {
				i++
				start := i
				for i < len(text) && (text[i] < 0x40 || text[i] > 0x7e) {
					i++
				}
				if i >= len(text) {
					break
				}
				params := text[start:i]
				command := text[i]
				i++
				if command == 'm' {
					if params == "" {
						params = "0"
					}
					parts := strings.Split(params, ";")
					for j := 0; j < len(parts); j++ {
						v, _ := strconv.Atoi(parts[j])
						switch {
						case v == 0:
							color = defaultColor
							bold = false
						case v == 1:
							bold = true
						case v == 22:
							bold = false
						case v == 39:
							color = defaultColor
						case v >= 30 && v <= 37:
							color = ansiColor(v - 30)
						case v >= 90 && v <= 97:
							color = ansiColor(v - 90 + 8)
						case v == 38 && j+4 < len(parts) && parts[j+1] == "2":
							r, _ := strconv.Atoi(parts[j+2])
							g, _ := strconv.Atoi(parts[j+3])
							bl, _ := strconv.Atoi(parts[j+4])
							color = style.RGB(uint8(max(0, min(255, r))), uint8(max(0, min(255, g))), uint8(max(0, min(255, bl))))
							j += 4
						case v == 38 && j+2 < len(parts) && parts[j+1] == "5":
							n, _ := strconv.Atoi(parts[j+2])
							color = ansiColor(n)
							j += 2
						}
					}
				}
				continue
			}
			if text[i] == ']' {
				i++
				for i < len(text) {
					if text[i] == 7 {
						i++
						break
					}
					if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
				continue
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if r == '\t' || r == '\n' || r >= 32 {
			b.WriteRune(r)
		}
	}
	flush()
	return runs
}

func ansiColor(n int) style.Color {
	base := []string{"#666666", "#c25e64", "#5b9b73", "#b39848", "#5c89c5", "#a17bb7", "#4f9da1", "#bbbbbb", "#888888", "#e07b80", "#84bc96", "#d0bb78", "#91b3e0", "#c0a1d2", "#82c0c4", "#eeeeee"}
	if n < 0 {
		n = 0
	}
	if n < 16 {
		return style.Hex(base[n])
	}
	if n >= 232 {
		v := uint8(min(255, 8+(n-232)*10))
		return style.RGB(v, v, v)
	}
	n -= 16
	v := func(c int) uint8 {
		if c == 0 {
			return 0
		}
		return uint8(55 + 40*c)
	}
	return style.RGB(v(n/36), v(n/6%6), v(n%6))
}

func plainLog(text string) string {
	var b strings.Builder
	for _, r := range parseLog(text, style.Color{}) {
		b.WriteString(r.text)
	}
	return b.String()
}

func (a *App) logSpans(text, query string) []ui.Span {
	var spans []ui.Span
	needle := []rune(query)
	for _, run := range parseLog(text, style.Palette.Text) {
		runes := []rune(run.text)
		weight := 400
		if run.bold {
			weight = 600
		}
		add := func(s string, highlight bool) {
			if s == "" {
				return
			}
			attrs := []style.Attr{style.TextColor(run.color), style.FontWeight(style.Weight(weight))}
			if highlight {
				attrs = append(attrs, style.Background(style.Palette.Accent.Alpha(.22)), style.Radius(2))
			}
			spans = append(spans, ui.Span{Text: s, Style: style.Of(attrs...)})
		}
		if len(needle) == 0 {
			add(run.text, false)
			continue
		}
		start := 0
		for i := 0; i+len(needle) <= len(runes); {
			if strings.EqualFold(string(runes[i:i+len(needle)]), query) {
				add(string(runes[start:i]), false)
				add(string(runes[i:i+len(needle)]), true)
				i += len(needle)
				start = i
			} else {
				i++
			}
		}
		add(string(runes[start:]), false)
	}
	return spans
}
