package model

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xmdhs/boxpilot/internal/gen/daemon"
)

type ConnectionRow struct {
	Connection                                           *daemon.Connection
	UplinkRate, DownlinkRate, UplinkTotal, DownlinkTotal uint64
	ClosedAt                                             int64 // Unix milliseconds; zero means active.
}

type LogEntry struct {
	ID      uint64
	Level   daemon.LogLevel
	Message string
}

// IndexFoldASCII returns the first index in s matching lowerASCII case-insensitively,
// or -1 if not found. Caller must ensure lowerASCII contains only lowercase ASCII bytes.
func IndexFoldASCII(s, lowerASCII string) int {
	n := len(lowerASCII)
	if n == 0 {
		return 0
	}
	if n > len(s) {
		return -1
	}
	first := lowerASCII[0]
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			b := s[i+j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != lowerASCII[j] {
				matched = false
				break
			}
		}
		if matched {
			return i
		}
	}
	return -1
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// ContainsFold reports whether s contains lowerQuery case-insensitively.
// Caller must pass lowerQuery already lowercased via strings.ToLower.
func ContainsFold(s, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	if isASCII(lowerQuery) {
		return IndexFoldASCII(s, lowerQuery) >= 0
	}
	return strings.Contains(strings.ToLower(s), lowerQuery)
}

// ContainsFoldBytes reports whether b contains lowerQuery case-insensitively
// without allocating when lowerQuery is ASCII.
func ContainsFoldBytes(b []byte, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	if isASCII(lowerQuery) {
		n := len(lowerQuery)
		if n > len(b) {
			return false
		}
		first := lowerQuery[0]
		limit := len(b) - n
		for i := 0; i <= limit; i++ {
			c := b[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != first {
				continue
			}
			matched := true
			for j := 1; j < n; j++ {
				ch := b[i+j]
				if ch >= 'A' && ch <= 'Z' {
					ch += 'a' - 'A'
				}
				if ch != lowerQuery[j] {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
		return false
	}
	return strings.Contains(strings.ToLower(string(b)), lowerQuery)
}

// FilterConnections returns a new slice, never rearranging rows. Search tokens
// are ANDed and use the dashboard's field syntax and case-insensitive matching.
func FilterConnections(rows []ConnectionRow, query, filter, sortMode string) []ConnectionRow {
	result := make([]ConnectionRow, 0, len(rows))
	tokens := strings.Fields(strings.ToLower(query))
	for _, row := range rows {
		if row.Connection == nil || (filter == "active" && row.ClosedAt != 0) || (filter == "closed" && row.ClosedAt == 0) {
			continue
		}
		if matches(row.Connection, tokens) {
			result = append(result, row)
		}
	}
	slices.SortStableFunc(result, func(a, b ConnectionRow) int {
		var order int
		switch sortMode {
		case "traffic":
			order = compareSum(b.UplinkRate, b.DownlinkRate, a.UplinkRate, a.DownlinkRate)
		case "trafficTotal":
			order = compareSum(b.UplinkTotal, b.DownlinkTotal, a.UplinkTotal, a.DownlinkTotal)
		}
		if order != 0 {
			return order
		}
		return cmp.Compare(b.Connection.CreatedAt, a.Connection.CreatedAt)
	})
	return result
}

func compareSum(a, b, c, d uint64) int {
	lo1, hi1 := bits.Add64(a, b, 0)
	lo2, hi2 := bits.Add64(c, d, 0)
	if n := cmp.Compare(hi1, hi2); n != 0 {
		return n
	}
	return cmp.Compare(lo1, lo2)
}

func matches(c *daemon.Connection, tokens []string) bool {
	for _, token := range tokens {
		key, value, field := strings.Cut(token, ":")
		matched := false
		if field {
			switch key {
			case "network":
				matched = strings.EqualFold(c.Network, value)
			case "inbound":
				matched = ContainsFold(c.Inbound, value)
			case "inbound.type":
				matched = ContainsFold(c.InboundType, value)
			case "source":
				matched = ContainsFold(c.Source, value)
			case "destination":
				matched = ContainsFold(c.Destination, value)
			case "outbound":
				matched = ContainsFold(c.Outbound, value)
			default:
				field = false
			}
		}
		if !field {
			matched = ContainsFold(c.Destination, token) || ContainsFold(c.Domain, token) || ContainsFold(c.Source, token) || ContainsFold(c.Outbound, token)
		}
		if !matched {
			return false
		}
	}
	return true
}

func FormatBytes(value uint64) string  { return formatUnits(value, 1000) }
func FormatMemory(value uint64) string { return formatUnits(value, 1024) }
func formatUnits(value, base uint64) string {
	units := [...]string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}
	v, i := float64(value), 0
	for v >= float64(base) && i < len(units)-1 {
		v /= float64(base)
		i++
	}
	var buf [32]byte
	var b []byte
	if i == 0 {
		b = strconv.AppendUint(buf[:0], value, 10)
	} else {
		b = strconv.AppendFloat(buf[:0], v, 'f', 1, 64)
		if len(b) >= 2 && b[len(b)-2] == '.' && b[len(b)-1] == '0' {
			b = b[:len(b)-2]
		}
	}
	b = append(b, ' ')
	b = append(b, units[i]...)
	return string(b)
}

// FormatDuration follows the dashboard's compact elapsed-time notation.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return fmt.Sprintf("%.0fms", float64(d)/float64(time.Millisecond))
	}
	s := d.Seconds()
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", s)
	}
	if d < time.Minute {
		return fmt.Sprintf("%.0fs", s)
	}
	minutes := int64(d / time.Minute)
	if d < time.Hour {
		return fmt.Sprintf("%dm %.0fs", minutes, s-float64(minutes*60))
	}
	return fmt.Sprintf("%dh %dm", minutes/60, minutes%60)
}
