package model

import (
	"math"
	"strings"
)

// ANSIRun is renderer independent. Color is #rrggbb, or empty for the
// renderer's default foreground. Each SGR replaces (not merges) the style,
// matching sing-box-dashboard and the native Apple client.
type ANSIRun struct {
	Text                    string
	Color                   string
	Bold, Italic, Underline bool
}

var ansiColors = [126]string{
	30: "#000000", 31: "#ff2159", 32: "#2ecc70", 33: "#e6e600",
	34: "#3399db", 35: "#9c59b5", 36: "#5cade3", 37: "#edf0f2",
}

func init() {
	for n := 38; n <= 125; n++ {
		adjusted := n % 125
		ansiColors[n] = formatHexRGB(byte(adjusted/36*51), byte(adjusted%36/6*51), byte(adjusted%6*51))
	}
}

func formatHexRGB(r, g, b byte) string {
	const hex = "0123456789abcdef"
	buf := [7]byte{'#', hex[r>>4], hex[r&15], hex[g>>4], hex[g&15], hex[b>>4], hex[b&15]}
	return string(buf[:])
}

// scanSGR matches \x1b\[[;\d]*m starting at start.
func scanSGR(text string, start int) (int, bool) {
	if start+2 >= len(text) || text[start] != 0x1b || text[start+1] != '[' {
		return 0, false
	}
	i := start + 2
	for i < len(text) {
		c := text[i]
		if c == 'm' {
			return i + 1, true
		}
		if c != ';' && (c < '0' || c > '9') {
			return 0, false
		}
		i++
	}
	return 0, false
}

func ParseANSI(text string) []ANSIRun {
	if text == "" {
		return nil
	}
	esc := strings.IndexByte(text, 0x1b)
	if esc < 0 {
		return []ANSIRun{{Text: text}}
	}
	var runs []ANSIRun
	style := ANSIRun{}
	cursor := 0
	for i := esc; i < len(text); {
		end, ok := scanSGR(text, i)
		if !ok {
			next := strings.IndexByte(text[i+1:], 0x1b)
			if next < 0 {
				break
			}
			i += 1 + next
			continue
		}
		if i > cursor {
			run := style
			run.Text = text[cursor:i]
			runs = append(runs, run)
		}
		style = ANSIRun{}
		params := text[i+2 : end-1]
		for p := 0; p < len(params); {
			sep := strings.IndexByte(params[p:], ';')
			var part string
			if sep < 0 {
				part = params[p:]
				p = len(params)
			} else {
				part = params[p : p+sep]
				p += sep + 1
			}
			if part == "" {
				continue
			}
			n := 0
			for k := 0; k < len(part); k++ {
				n = n*10 + int(part[k]-'0')
			}
			if n == 0 {
				style = ANSIRun{}
				break
			}
			switch n {
			case 1:
				style.Bold = true
			case 3:
				style.Italic = true
			case 4:
				style.Underline = true
			default:
				if n >= 30 && n < len(ansiColors) {
					style.Color = ansiColors[n]
				}
			}
		}
		cursor = end
		next := strings.IndexByte(text[cursor:], 0x1b)
		if next < 0 {
			break
		}
		i = cursor + next
	}
	if cursor < len(text) {
		style.Text = text[cursor:]
		runs = append(runs, style)
	}
	return runs
}

func StripANSI(text string) string {
	esc := strings.IndexByte(text, 0x1b)
	if esc < 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	cursor := 0
	for i := esc; i < len(text); {
		end, ok := scanSGR(text, i)
		if !ok {
			next := strings.IndexByte(text[i+1:], 0x1b)
			if next < 0 {
				break
			}
			i += 1 + next
			continue
		}
		if i > cursor {
			b.WriteString(text[cursor:i])
		}
		cursor = end
		next := strings.IndexByte(text[cursor:], 0x1b)
		if next < 0 {
			break
		}
		i = cursor + next
	}
	if cursor == 0 {
		return text
	}
	if cursor < len(text) {
		b.WriteString(text[cursor:])
	}
	return b.String()
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseHexRGB(s string) ([3]float64, bool) {
	var out [3]float64
	if len(s) != 7 || s[0] != '#' {
		return out, false
	}
	for i := range 3 {
		hi, ok1 := hexVal(s[1+i*2])
		lo, ok2 := hexVal(s[2+i*2])
		if !ok1 || !ok2 {
			return out, false
		}
		out[i] = float64(hi<<4 | lo)
	}
	return out, true
}

func srgbLuminance(c [3]float64) float64 {
	for i, v := range c {
		v /= 255
		if v <= .04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
	return .2126*c[0] + .7152*c[1] + .0722*c[2]
}

// ANSIColor adjusts a hex foreground against a hex background to WCAG 4.5:1,
// using the same contrast algorithm as the dashboard. Invalid colors are left alone.
func ANSIColor(color, background string) string {
	c, ok := parseHexRGB(color)
	if !ok {
		return color
	}
	bg, ok := parseHexRGB(background)
	if !ok {
		return color
	}
	bgLum := srgbLuminance(bg)
	contrast := func(fg [3]float64) float64 {
		a := srgbLuminance(fg)
		if a > bgLum {
			return (a + .05) / (bgLum + .05)
		}
		return (bgLum + .05) / (a + .05)
	}
	if contrast(c) >= 4.5 {
		return color
	}
	lightBg := bgLum > .5
	low, high, best := 0., 1., c
	for range 10 {
		mid := (low + high) / 2
		var adjusted [3]float64
		for i, v := range c {
			if lightBg {
				adjusted[i] = v * (1 - mid)
			} else {
				adjusted[i] = v + (255-v)*mid
			}
		}
		if contrast(adjusted) >= 4.5 {
			best = adjusted
			high = mid
		} else {
			low = mid
		}
	}
	return formatHexRGB(byte(math.Round(best[0])), byte(math.Round(best[1])), byte(math.Round(best[2])))
}
