package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/storage"
	"github.com/xmdhs/boxpilot/locales"
)

var (
	colorCard  = style.LightDark(style.Hex("#ffffff"), style.Hex("#292929"))
	colorFaint = style.LightDark(style.Hex("#9c9c9c"), style.Hex("#7d7d7d"))
	colorBad   = style.LightDark(style.Hex("#c25e32"), style.Hex("#db8a62"))
)

var (
	dialogBackdropStyle = style.Background(style.RGBA(0, 0, 0, .32))
	cardBoxStyle        = style.Of(
		style.Width(style.Fill),
		style.Padding(20),
		style.Gap(14),
		style.Radius(16),
		style.Background(colorCard),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, .035)}),
	)
)

type palette struct {
	bg, surface, card, text, muted, faint, border, hover, accent, soft, onAccent, good, medium, bad, danger style.Color
	dark                                                                                                    bool
	theme                                                                                                   *ui.Theme
}

func makePalette(dark bool, accent string) palette {
	p := palette{dark: dark, bg: style.Hex("#fafafa"), surface: style.Hex("#f0f0f0"), card: style.Hex("#ffffff"), text: style.Hex("#1a1a1a"), muted: style.Hex("#6e6e6e"), faint: style.Hex("#9c9c9c"), border: style.RGBA(0, 0, 0, .09), hover: style.RGBA(0, 0, 0, .05), good: style.Hex("#3d8168"), medium: style.Hex("#a8742f"), bad: style.Hex("#c25e32"), danger: style.Hex("#ab2b3f")}
	if dark {
		p.bg = style.Hex("#1e1e1e")
		p.surface = style.Hex("#181818")
		p.card = style.Hex("#292929")
		p.text = style.Hex("#ededed")
		p.muted = style.Hex("#a8a8a8")
		p.faint = style.Hex("#7d7d7d")
		p.border = style.RGBA(255, 255, 255, .09)
		p.hover = style.RGBA(255, 255, 255, .06)
		p.good = style.Hex("#7cb89e")
		p.medium = style.Hex("#d3a45e")
		p.bad = style.Hex("#db8a62")
		p.danger = style.Hex("#e3838f")
	}
	colors := map[string]string{"blue": "#007aff", "purple": "#a550a7", "pink": "#f74f9e", "red": "#ff5257", "orange": "#f7821b", "yellow": "#ffc600", "green": "#62ba46", "graphite": "#8c8c8c"}
	p.accent = p.text
	if color, ok := colors[accent]; ok {
		p.accent = style.Hex(color)
	} else if len(accent) == 7 && strings.HasPrefix(accent, "#") {
		p.accent = style.Hex(accent)
	}
	p.soft = p.accent.Alpha(.11)
	p.onAccent = style.Hex("#ffffff")
	if (float64(p.accent.R)*.2126 + float64(p.accent.G)*.7152 + float64(p.accent.B)*.0722) > 155 {
		p.onAccent = style.Hex("#1a1a1a")
	}
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Background = p.bg
	t.Surface = p.surface
	t.SurfaceHover = p.hover
	t.SurfacePressed = p.soft
	t.Text = p.text
	t.TextMuted = p.muted
	t.Border = p.border
	t.Accent = p.accent
	t.AccentHover = p.accent
	t.AccentPressed = p.accent
	t.AccentText = p.onAccent
	t.InactiveAccent = p.accent
	t.Focus = p.accent
	t.Danger = p.danger
	t.Success = p.good
	t.Warning = p.medium
	t.FontSize = 13
	t.Radius = 10
	t.Spacing = 4
	p.theme = t
	return p
}

func (a *App) language() string {
	var lang string
	if a.settings != nil {
		lang = a.settings.Peek().Language
	}
	for _, tag := range locales.Catalog.Languages() {
		if lang == tag {
			return tag
		}
	}
	return "zh-Hans"
}

// Language returns the supported catalog language selected in persisted settings.
func (a *App) Language() string { return a.language() }

func (a *App) setLanguage(language string) {
	supported := false
	for _, tag := range locales.Catalog.Languages() {
		if tag == language {
			supported = true
			break
		}
	}
	if !supported {
		language = "zh-Hans"
		if a.language() == "en" {
			language = "en"
		}
	}
	if a.settings == nil {
		a.settings = ui.NewStore(storage.Defaults())
	}
	a.settings.Update(func(s *storage.Settings) { s.Language = language })
	mygo.App.SetLocale(language)
	if a.desktop != nil {
		a.desktop.SetLanguage(language)
	}
}

func (a *App) label(text string) ui.Element {
	return ui.Text(text).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
}

func (a *App) labelDyn(fn func() string) ui.Element {
	return ui.Text(fn).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
}

func transitionedButton[V ui.StringValue](label V) ui.Element {
	return ui.Button(label).Style(interactionTransition)
}

func transitionedPrimaryButton[V ui.StringValue](label V) ui.Element {
	return ui.PrimaryButton(label).Style(interactionTransition)
}

// transitionedSelect animates the select trigger's colors; MyGo owns the popup.
func transitionedSelect[V ui.ListValue[string]](selected *ui.Signal[string], options V) ui.Element {
	return ui.Select(selected, options).Style(interactionTransition)
}

func transitionedSwitch(on *ui.Signal[bool], label string) ui.Element {
	return ui.Switch(on, "").Label(label).Style(interactionTransition)
}

func transitionedCheckbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label).Style(interactionTransition)
}

func (a *App) card(title string, body func()) ui.Element {
	return ui.Column().Style(cardBoxStyle).Children(func() {
		if title != "" {
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Bold))
		}
		body()
	})
}

func (a *App) pill(label string, color style.Color) {
	ui.Text(label).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(color), style.Background(color.Alpha(.12)), style.Radius(999), style.Padding(3, 8))
}

func (a *App) pillDyn(label func() string, color func() style.Color) {
	ui.Text(label).Style(
		style.FontSize(11),
		style.FontWeight(600),
		style.Radius(999),
		style.Padding(3, 8),
		style.Dynamic(func() style.Attr {
			c := color()
			return style.Of(style.TextColor(c), style.Background(c.Alpha(.12)))
		}),
	)
}

func (a *App) line(label, value string) {
	if value == "" {
		return
	}
	ui.Row().Style(style.Gap(12), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		a.label(label).Style(style.Grow(1))
		ui.Text(value).Style(style.Font("monospace"), style.FontSize(12), style.MaxWidth(500)).Selectable()
	})
}

func (a *App) lineDyn(label string, value func() string) {
	ui.Show(func() bool { return value() != "" }, func() {
		ui.Row().Style(style.Gap(12), style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			a.label(label).Style(style.Grow(1))
			ui.Text(value).Style(style.Font("monospace"), style.FontSize(12), style.MaxWidth(500)).Selectable()
		})
	})
}

func (a *App) field(label string, fn func()) {
	ui.Column().Style(style.Gap(6), style.Width(style.Fill)).Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Bold))
		fn()
	})
}

func (a *App) setting(title, hint string, fn func()) {
	ui.Row().Style(style.Width(style.Fill), style.Padding(8, 0, 8, 0), style.Gap(18), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(3)).Children(func() {
			ui.Text(title)
			if hint != "" {
				a.label(hint)
			}
		})
		fn()
	})
}

func (a *App) empty(message string) {
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(24), style.Gap(12)).Children(func() {
		a.label(message)
	})
}

func (a *App) statusColor(phase string) style.Color {
	switch phase {
	case "active", "running":
		return style.Palette.Success
	case "connecting", "starting", "stopping", "checking":
		return style.Palette.Warning
	case "error":
		return style.Palette.Danger
	}
	return colorFaint
}

func (a *App) sparkline(values *ui.Store[[]float64]) {
	var box ui.Element
	box = ui.Box().Style(style.Height(58), style.Width(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		data := values.Peek()
		if len(data) < 2 {
			return
		}
		peak := float64(1)
		for _, v := range data {
			peak = math.Max(peak, v)
		}
		peak *= 1.2
		var line, area ui.Path
		area.MoveTo(r.X, r.Y+r.H)
		for i, v := range data {
			x := r.X + r.W*float32(i)/float32(len(data)-1)
			y := r.Y + r.H - 5 - float32(v/peak)*(r.H-10)
			if i == 0 {
				line.MoveTo(x, y)
			} else {
				line.LineTo(x, y)
			}
			area.LineTo(x, y)
		}
		area.LineTo(r.X+r.W, r.Y+r.H).Close()
		ink := style.Palette.Accent
		p.FillPath(&area, ink.Alpha(.09))
		p.StrokePath(&line, 1.6, ink)
	})
	ui.Effect(func() {
		values.Get()
		box.Repaint()
	})
}

func (a *App) iconButton(key, label, glyph string, fn func()) {
	a.iconButtonDisabled(key, label, glyph, false, fn)
}

func (a *App) iconButtonDisabled(key, label, glyph string, disabled bool, fn func()) {
	a.iconButtonDisabledFn(key, label, glyph, func() bool { return disabled }, fn)
}

func (a *App) iconButtonDisabledFn(key, label, glyph string, disabled func() bool, fn func()) {
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		style.Width(30),
		style.Height(30),
		style.Radius(8),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		interactionTransition,
	).Disabled(disabled)
	b.Children(func() {
		name := map[string]string{"×": "close", "+": "add", "⚙": "tune", "☰": "menu", "↻": "sync", "↑": "expand_less", "↓": "expand_more", "speed": "speed"}[glyph]
		if name == "" {
			name = glyph
		}
		if icon := icons[name]; icon != nil {
			ui.Icon(icon).Style(style.Width(17), style.Height(17))
		} else {
			ui.Text(glyph).Style(style.FontSize(17))
		}
	})
	b.OnClick(fn)
}

func humanRate(n int64) string {
	v := float64(n)
	unit := "bps"
	if v >= 1e9 {
		v /= 1e9
		unit = "Gbps"
	} else if v >= 1e6 {
		v /= 1e6
		unit = "Mbps"
	} else if v >= 1e3 {
		v /= 1e3
		unit = "kbps"
	}
	return fmt.Sprintf("%.1f %s", v, unit)
}
