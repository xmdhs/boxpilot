package api

import (
	"fmt"
	"testing"

	"github.com/xmdhs/boxpilot/internal/gen/daemon"
)

func populatedCache() *cache {
	s := newCache()
	events := make([]*daemon.ConnectionEvent, 0, 2000)
	for i := range 1000 {
		id := fmt.Sprintf("active-%04d", i)
		events = append(events, &daemon.ConnectionEvent{
			Id: id,
			Connection: &daemon.Connection{
				Id:            id,
				Inbound:       "mixed-in",
				InboundType:   "mixed",
				Network:       "tcp",
				Source:        fmt.Sprintf("127.0.0.1:%d", 10000+i),
				Destination:   "1.1.1.1:443",
				Domain:        fmt.Sprintf("api-%d.example.com", i),
				Outbound:      "proxy",
				OutboundType:  "shadowsocks",
				ChainList:     []string{"proxy", "hk-01"},
				ProcessInfo:   &daemon.ProcessInfo{ProcessId: uint32(i + 1), ProcessPath: "/usr/bin/curl"},
				CreatedAt:     int64(1700000000000 + i),
				UplinkTotal:   int64(i * 1024),
				DownlinkTotal: int64(i * 4096),
			},
		})
	}
	for i := range 1000 {
		id := fmt.Sprintf("closed-%04d", i)
		events = append(events, &daemon.ConnectionEvent{
			Id: id,
			Connection: &daemon.Connection{
				Id:          id,
				Network:     "udp",
				Destination: "8.8.8.8:53",
				Outbound:    "direct",
				CreatedAt:   int64(1699999000000 + i),
				ClosedAt:    int64(1699999500000 + i),
			},
		})
	}
	s.connections(&daemon.ConnectionEvents{Events: events})
	msgs := make([]*daemon.Log_Message, 3000)
	for i := range msgs {
		msgs[i] = &daemon.Log_Message{Level: daemon.LogLevel_INFO, Message: fmt.Sprintf("\x1b[32mINFO\x1b[0m [12345] inbound/mixed: connection to api-%d.example.com:443", i)}
	}
	s.logs(&daemon.Log{Messages: msgs})
	s.ServiceStatus = &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTED}
	s.status(&daemon.Status{Memory: 64 << 20, Goroutines: 120, Uplink: 12345, Downlink: 67890})
	s.Groups = make([]*daemon.Group, 5)
	for i := range s.Groups {
		items := make([]*daemon.GroupItem, 10)
		for j := range items {
			items[j] = &daemon.GroupItem{Tag: fmt.Sprintf("node-%d-%d", i, j), Type: "shadowsocks", UrlTestDelay: int32(50 + j)}
		}
		s.Groups[i] = &daemon.Group{Tag: fmt.Sprintf("group-%d", i), Type: "selector", Selectable: true, Selected: "node-0-0", Items: items}
	}
	s.Outbounds = make([]*daemon.GroupItem, 20)
	for i := range s.Outbounds {
		s.Outbounds[i] = &daemon.GroupItem{Tag: fmt.Sprintf("out-%d", i), Type: "direct"}
	}
	s.Modes = []string{"rule", "global", "direct"}
	return s
}

func BenchmarkCacheSnapshot(b *testing.B) {
	s := populatedCache()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = s.snapshot()
	}
}

func BenchmarkCacheConnectionsUpdate(b *testing.B) {
	s := populatedCache()
	batch := &daemon.ConnectionEvents{Events: make([]*daemon.ConnectionEvent, 10)}
	for i := range batch.Events {
		batch.Events[i] = &daemon.ConnectionEvent{
			Type:          daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE,
			Id:            fmt.Sprintf("active-%04d", i),
			UplinkDelta:   512,
			DownlinkDelta: 2048,
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s.connections(batch)
	}
}

func BenchmarkCacheLogsAppend(b *testing.B) {
	s := populatedCache()
	batch := &daemon.Log{Messages: []*daemon.Log_Message{
		{Level: daemon.LogLevel_INFO, Message: "INFO [12345] inbound/mixed: connection established"},
		{Level: daemon.LogLevel_WARN, Message: "WARN [12346] dns: exchange timeout"},
	}}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s.logs(batch)
	}
}
