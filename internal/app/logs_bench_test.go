package app

import (
	"fmt"
	"testing"

	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/model"
)

func BenchmarkFilterLogs(b *testing.B) {
	entries := make([]model.LogEntry, 3000)
	for i := range entries {
		entries[i] = model.LogEntry{
			ID:      uint64(i + 1),
			Level:   daemon.LogLevel_INFO,
			Message: fmt.Sprintf("\x1b[32mINFO\x1b[0m [12345] inbound/mixed: connection to api-%d.example.com:443", i),
		}
	}
	a := &App{}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = a.filterLogs(entries, false, "example.com", "all")
	}
}

func BenchmarkPlainLogANSI(b *testing.B) {
	text := "\x1b[32mINFO\x1b[0m [12345] \x1b[36minbound/mixed\x1b[0m: connection to api.example.com:443"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = plainLog(text)
	}
}

func BenchmarkPlainLogClean(b *testing.B) {
	text := "INFO [12345] inbound/mixed: connection to api.example.com:443"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = plainLog(text)
	}
}

func BenchmarkLogSpans(b *testing.B) {
	a := &App{}
	text := "\x1b[32mINFO\x1b[0m [12345] \x1b[36minbound/mixed\x1b[0m: connection to api.example.com:443 via proxy-hk-01"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = a.logSpans(text, "example")
	}
}
