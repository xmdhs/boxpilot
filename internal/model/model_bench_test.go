package model

import (
	"fmt"
	"testing"

	"github.com/xmdhs/boxpilot/internal/gen/daemon"
)

func BenchmarkFilterConnections(b *testing.B) {
	rows := make([]ConnectionRow, 1500)
	for i := range rows {
		closedAt := int64(0)
		if i%3 == 0 {
			closedAt = int64(1700000000000 + i)
		}
		rows[i] = ConnectionRow{
			Connection: &daemon.Connection{
				Id:          fmt.Sprintf("conn-%04d", i),
				Network:     "tcp",
				Inbound:     "mixed-in",
				InboundType: "mixed",
				Source:      fmt.Sprintf("127.0.0.1:%d", 10000+i),
				Destination: "1.1.1.1:443",
				Domain:      fmt.Sprintf("api-%d.example.com", i),
				Outbound:    "Proxy-HK",
				CreatedAt:   int64(1700000000000 + i),
			},
			UplinkRate:    uint64(i * 10),
			DownlinkRate:  uint64(i * 50),
			UplinkTotal:   uint64(i * 1024),
			DownlinkTotal: uint64(i * 4096),
			ClosedAt:      closedAt,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = FilterConnections(rows, "example.com network:tcp outbound:proxy", "active", "traffic")
	}
}

func BenchmarkParseANSI(b *testing.B) {
	text := "\x1b[1;32mINFO\x1b[0m [12345] \x1b[36minbound/mixed\x1b[0m: connection to api.example.com:443 via \x1b[33mProxy\x1b[0m"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = ParseANSI(text)
	}
}

func BenchmarkStripANSI(b *testing.B) {
	text := "\x1b[1;32mINFO\x1b[0m [12345] \x1b[36minbound/mixed\x1b[0m: connection to api.example.com:443 via \x1b[33mProxy\x1b[0m"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = StripANSI(text)
	}
}

func BenchmarkStripANSIPlain(b *testing.B) {
	text := "INFO [12345] inbound/mixed: connection to api.example.com:443 via Proxy"
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = StripANSI(text)
	}
}

func BenchmarkANSIColor(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = ANSIColor("#3399db", "#1e1e1e")
	}
}

func BenchmarkFormatBytes(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = FormatBytes(1536000)
	}
}
