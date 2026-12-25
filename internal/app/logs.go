package app

import (
	"context"
	"strings"
	"unicode"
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
	var scratch []byte
	for _, e := range entries {
		if level != "all" && e.Level.String() != level {
			continue
		}
		if q != "" {
			if !needsLogSanitize(e.Message) {
				if !model.ContainsFold(e.Message, q) {
					continue
				}
			} else {
				scratch = appendPlainLog(scratch[:0], e.Message)
				if !model.ContainsFoldBytes(scratch, q) {
					continue
				}
			}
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
				}).Style(style.Font("monospace"), style.FontSize(12), style.Grow(1))
			})
		}).FollowEnd().Style(style.Grow(1), style.Width(style.Fill), style.Background(colorCard), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(12))
		logList.Selectable()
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

var ansiBaseColors = [16]style.Color{
	style.Hex("#666666"), style.Hex("#c25e64"), style.Hex("#5b9b73"), style.Hex("#b39848"),
	style.Hex("#5c89c5"), style.Hex("#a17bb7"), style.Hex("#4f9da1"), style.Hex("#bbbbbb"),
	style.Hex("#888888"), style.Hex("#e07b80"), style.Hex("#84bc96"), style.Hex("#d0bb78"),
	style.Hex("#91b3e0"), style.Hex("#c0a1d2"), style.Hex("#82c0c4"), style.Hex("#eeeeee"),
}

func needsLogSanitize(text string) bool {
	for i := 0; i < len(text); i++ {
		if c := text[i]; c < 32 && c != '\t' && c != '\n' {
			return true
		}
	}
	return false
}

// skipEscape advances past an ESC sequence starting at text[i] == 0x1b.
// For CSI sequences, it returns params and command byte; otherwise ok is false.
func skipEscape(text string, i int) (next int, params string, cmd byte, isCSI bool) {
	i++
	if i >= len(text) {
		return i, "", 0, false
	}
	switch text[i] {
	case '[':
		i++
		start := i
		for i < len(text) && (text[i] < 0x40 || text[i] > 0x7e) {
			i++
		}
		if i >= len(text) {
			return i, "", 0, false
		}
		return i + 1, text[start:i], text[i], true
	case ']':
		i++
		for i < len(text) {
			if text[i] == 7 {
				return i + 1, "", 0, false
			}
			if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
				return i + 2, "", 0, false
			}
			i++
		}
		return i, "", 0, false
	default:
		return i + 1, "", 0, false
	}
}

func parseSGRInt(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func nextSGRParam(params string, pos int) (int, int, bool) {
	if pos > len(params) {
		return 0, pos, false
	}
	sep := strings.IndexByte(params[pos:], ';')
	if sep < 0 {
		return parseSGRInt(params[pos:]), len(params) + 1, true
	}
	return parseSGRInt(params[pos : pos+sep]), pos + sep + 1, true
}

// 只解释 SGR 样式；丢弃 OSC/其他终端控制，不把服务端文本变成可执行链接。
func parseLog(text string, defaultColor style.Color) []ansiRun {
	if !needsLogSanitize(text) {
		if text == "" {
			return nil
		}
		return []ansiRun{{text, defaultColor, false}}
	}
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
			next, params, cmd, isCSI := skipEscape(text, i)
			i = next
			if isCSI && cmd == 'm' {
				if params == "" {
					color = defaultColor
					bold = false
					continue
				}
				for pos := 0; pos <= len(params); {
					v, nextPos, ok := nextSGRParam(params, pos)
					if !ok {
						break
					}
					pos = nextPos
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
					case v == 38:
						mode, p2, ok2 := nextSGRParam(params, pos)
						if !ok2 {
							break
						}
						if mode == 2 {
							r, p3, ok3 := nextSGRParam(params, p2)
							g, p4, ok4 := nextSGRParam(params, p3)
							bl, p5, ok5 := nextSGRParam(params, p4)
							if ok3 && ok4 && ok5 {
								color = style.RGB(uint8(max(0, min(255, r))), uint8(max(0, min(255, g))), uint8(max(0, min(255, bl))))
								pos = p5
							}
						} else if mode == 5 {
							n, p3, ok3 := nextSGRParam(params, p2)
							if ok3 {
								color = ansiColor(n)
								pos = p3
							}
						}
					}
				}
			}
			continue
		}
		if c := text[i]; c < 32 && c != '\t' && c != '\n' {
			i++
			continue
		}
		segStart := i
		for i < len(text) {
			if c := text[i]; c < 32 && c != '\t' && c != '\n' {
				break
			}
			i++
		}
		if b.Len() == 0 && (i == len(text) || text[i] == 0x1b) {
			runs = append(runs, ansiRun{text[segStart:i], color, bold})
		} else {
			b.WriteString(text[segStart:i])
		}
	}
	flush()
	return runs
}

func ansiColor(n int) style.Color {
	if n < 0 {
		n = 0
	}
	if n < 16 {
		return ansiBaseColors[n]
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

func appendPlainLog(dst []byte, text string) []byte {
	for i := 0; i < len(text); {
		if text[i] == 0x1b {
			i, _, _, _ = skipEscape(text, i)
			continue
		}
		if c := text[i]; c < 32 && c != '\t' && c != '\n' {
			i++
			continue
		}
		segStart := i
		for i < len(text) {
			if c := text[i]; c < 32 && c != '\t' && c != '\n' {
				break
			}
			i++
		}
		dst = append(dst, text[segStart:i]...)
	}
	return dst
}

func plainLog(text string) string {
	if !needsLogSanitize(text) {
		return text
	}
	return string(appendPlainLog(make([]byte, 0, len(text)), text))
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func (a *App) logSpans(text, query string) []ui.Span {
	runs := parseLog(text, style.Palette.Text)
	if len(runs) == 0 {
		return nil
	}
	spans := make([]ui.Span, 0, len(runs))
	asciiQuery := query != "" && isASCIIString(query)
	var lowerQuery string
	var lowerNeedle []rune
	if asciiQuery {
		lowerQuery = strings.ToLower(query)
	} else if query != "" {
		lowerNeedle = []rune(strings.ToLower(query))
	}
	for _, run := range runs {
		weight := style.Weight(400)
		if run.bold {
			weight = style.Weight(600)
		}
		normalStyle := style.Of(style.TextColor(run.color), style.FontWeight(weight))
		if query == "" {
			if run.text != "" {
				spans = append(spans, ui.Span{Text: run.text, Style: normalStyle})
			}
			continue
		}
		hlStyle := style.Of(style.TextColor(run.color), style.FontWeight(weight), style.Background(style.Palette.Accent.Alpha(.22)), style.Radius(2))
		if asciiQuery {
			s := run.text
			for len(s) > 0 {
				idx := model.IndexFoldASCII(s, lowerQuery)
				if idx < 0 {
					spans = append(spans, ui.Span{Text: s, Style: normalStyle})
					break
				}
				if idx > 0 {
					spans = append(spans, ui.Span{Text: s[:idx], Style: normalStyle})
				}
				end := idx + len(lowerQuery)
				spans = append(spans, ui.Span{Text: s[idx:end], Style: hlStyle})
				s = s[end:]
			}
			continue
		}
		runes := []rune(run.text)
		start := 0
		nLen := len(lowerNeedle)
		for i := 0; i+nLen <= len(runes); {
			matched := true
			for j := range nLen {
				if unicode.ToLower(runes[i+j]) != lowerNeedle[j] {
					matched = false
					break
				}
			}
			if matched {
				if i > start {
					spans = append(spans, ui.Span{Text: string(runes[start:i]), Style: normalStyle})
				}
				spans = append(spans, ui.Span{Text: string(runes[i : i+nLen]), Style: hlStyle})
				i += nLen
				start = i
			} else {
				i++
			}
		}
		if start < len(runes) {
			spans = append(spans, ui.Span{Text: string(runes[start:]), Style: normalStyle})
		}
	}
	return spans
}
