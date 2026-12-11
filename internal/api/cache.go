package api

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/model"
)

const historyLimit = 30
const logLimit = 3000
const closedLimit = 1000

type cache struct {
	Snapshot
	rows        map[string]model.ConnectionRow
	closedCount int
	sortedIDs   []string
	idsDirty    bool
	logSequence uint64
}

func newCache() *cache {
	return &cache{Snapshot: Snapshot{Phase: "connecting", StreamErrors: map[string]string{}}, rows: map[string]model.ConnectionRow{}}
}

func (s *cache) resetConnections() {
	clear(s.rows)
	s.closedCount = 0
	s.sortedIDs = s.sortedIDs[:0]
	s.idsDirty = false
}

func positive(n int64) uint64 {
	if n <= 0 {
		return 0
	}
	return uint64(n)
}

func add(a, b uint64) uint64 {
	if math.MaxUint64-a < b {
		return math.MaxUint64
	}
	return a + b
}

func (s *cache) status(msg *daemon.Status) {
	s.Status = msg
	s.UploadHistory = appendHistory(s.UploadHistory, float64(positive(msg.Uplink)))
	s.DownloadHistory = appendHistory(s.DownloadHistory, float64(positive(msg.Downlink)))
}

func appendHistory(history []float64, value float64) []float64 {
	if len(history) < historyLimit {
		return append(history, value)
	}
	copy(history, history[len(history)-historyLimit+1:])
	history = history[:historyLimit]
	history[historyLimit-1] = value
	return history
}

func (s *cache) logs(msg *daemon.Log) {
	if msg.Reset_ {
		clear(s.Logs)
		s.Logs = s.Logs[:0]
	}
	for _, entry := range msg.Messages {
		if entry == nil {
			continue
		}
		s.logSequence++
		s.Logs = append(s.Logs, model.LogEntry{ID: s.logSequence, Level: entry.Level, Message: entry.Message})
	}
	if len(s.Logs) > logLimit {
		excess := len(s.Logs) - logLimit
		copy(s.Logs, s.Logs[excess:])
		clear(s.Logs[logLimit:])
		s.Logs = s.Logs[:logLimit]
	}
}

func (s *cache) connections(msg *daemon.ConnectionEvents) {
	if msg.Reset_ {
		s.resetConnections()
	}
	for _, event := range msg.Events {
		if event == nil {
			continue
		}
		id := event.Id
		if id == "" && event.Connection != nil {
			id = event.Connection.Id
		}
		if id == "" {
			continue
		}
		row, exists := s.rows[id]
		oldClosed := row.ClosedAt
		switch event.Type {
		case daemon.ConnectionEventType_CONNECTION_EVENT_NEW:
			if event.Connection == nil {
				continue
			}
			row = model.ConnectionRow{Connection: event.Connection, UplinkTotal: positive(event.Connection.UplinkTotal), DownlinkTotal: positive(event.Connection.DownlinkTotal), ClosedAt: event.Connection.ClosedAt}
			if row.ClosedAt < 0 {
				row.ClosedAt = 0
			}
		case daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE:
			if !exists || row.ClosedAt != 0 {
				continue
			}
			row.UplinkRate = positive(event.UplinkDelta)
			row.DownlinkRate = positive(event.DownlinkDelta)
			row.UplinkTotal = add(row.UplinkTotal, row.UplinkRate)
			row.DownlinkTotal = add(row.DownlinkTotal, row.DownlinkRate)
		case daemon.ConnectionEventType_CONNECTION_EVENT_CLOSED:
			if event.Connection != nil {
				row = model.ConnectionRow{Connection: event.Connection, UplinkTotal: positive(event.Connection.UplinkTotal), DownlinkTotal: positive(event.Connection.DownlinkTotal)}
			} else if !exists {
				continue
			}
			row.UplinkRate, row.DownlinkRate = 0, 0
			row.ClosedAt = event.ClosedAt
			if row.ClosedAt <= 0 && event.Connection != nil {
				row.ClosedAt = event.Connection.ClosedAt
			}
			if row.ClosedAt <= 0 {
				row.ClosedAt = time.Now().UnixMilli()
			}
		default:
			continue
		}
		if exists && oldClosed != 0 {
			s.closedCount--
		}
		if row.ClosedAt != 0 {
			s.closedCount++
		}
		if !exists {
			s.idsDirty = true
		}
		s.rows[id] = row
	}
	if s.closedCount <= closedLimit {
		return
	}
	type closed struct {
		id string
		at int64
	}
	entries := make([]closed, 0, s.closedCount)
	for id, row := range s.rows {
		if row.ClosedAt != 0 {
			entries = append(entries, closed{id, row.ClosedAt})
		}
	}
	if len(entries) > closedLimit {
		slices.SortFunc(entries, func(a, b closed) int {
			if n := cmp.Compare(a.at, b.at); n != 0 {
				return n
			}
			return cmp.Compare(a.id, b.id)
		})
		for _, entry := range entries[:len(entries)-closedLimit] {
			delete(s.rows, entry.id)
			s.closedCount--
			s.idsDirty = true
		}
	}
}

func cloneServiceStatus(src *daemon.ServiceStatus) *daemon.ServiceStatus {
	if src == nil {
		return nil
	}
	return &daemon.ServiceStatus{Status: src.Status, ErrorMessage: src.ErrorMessage}
}

func cloneStatus(src *daemon.Status) *daemon.Status {
	if src == nil {
		return nil
	}
	return &daemon.Status{
		Memory:           src.Memory,
		Goroutines:       src.Goroutines,
		ConnectionsIn:    src.ConnectionsIn,
		ConnectionsOut:   src.ConnectionsOut,
		TrafficAvailable: src.TrafficAvailable,
		Uplink:           src.Uplink,
		Downlink:         src.Downlink,
		UplinkTotal:      src.UplinkTotal,
		DownlinkTotal:    src.DownlinkTotal,
	}
}

func cloneGroupItems(src []*daemon.GroupItem) []*daemon.GroupItem {
	if len(src) == 0 {
		return nil
	}
	backing := make([]daemon.GroupItem, len(src))
	out := make([]*daemon.GroupItem, len(src))
	for i, item := range src {
		if item == nil {
			continue
		}
		backing[i] = daemon.GroupItem{
			Tag:          item.Tag,
			Type:         item.Type,
			UrlTestTime:  item.UrlTestTime,
			UrlTestDelay: item.UrlTestDelay,
		}
		out[i] = &backing[i]
	}
	return out
}

func cloneGroups(src []*daemon.Group) []*daemon.Group {
	if len(src) == 0 {
		return nil
	}
	backing := make([]daemon.Group, len(src))
	out := make([]*daemon.Group, len(src))
	for i, g := range src {
		if g == nil {
			continue
		}
		backing[i] = daemon.Group{
			Tag:        g.Tag,
			Type:       g.Type,
			Selectable: g.Selectable,
			Selected:   g.Selected,
			IsExpand:   g.IsExpand,
			Items:      cloneGroupItems(g.Items),
		}
		out[i] = &backing[i]
	}
	return out
}

// snapshot detaches every map, slice and protobuf, so callers can retain and
// even mutate a published snapshot without racing with stream merges.
func (s *cache) snapshot() Snapshot {
	out := s.Snapshot
	out.ServiceStatus = cloneServiceStatus(s.ServiceStatus)
	out.Status = cloneStatus(s.Status)
	out.UploadHistory = slices.Clone(s.UploadHistory)
	out.DownloadHistory = slices.Clone(s.DownloadHistory)
	out.Groups = cloneGroups(s.Groups)
	out.Outbounds = cloneGroupItems(s.Outbounds)
	out.Modes = slices.Clone(s.Modes)
	out.Logs = slices.Clone(s.Logs)
	out.StreamErrors = make(map[string]string, len(s.StreamErrors))
	maps.Copy(out.StreamErrors, s.StreamErrors)

	n := len(s.rows)
	if n == 0 {
		out.Connections = []model.ConnectionRow{}
		return out
	}
	if s.idsDirty || len(s.sortedIDs) != n {
		if cap(s.sortedIDs) < n {
			s.sortedIDs = make([]string, 0, n)
		} else {
			s.sortedIDs = s.sortedIDs[:0]
		}
		for id := range s.rows {
			s.sortedIDs = append(s.sortedIDs, id)
		}
		slices.Sort(s.sortedIDs)
		s.idsDirty = false
	}

	var procCount, chainCount int
	for _, id := range s.sortedIDs {
		if c := s.rows[id].Connection; c != nil {
			if c.ProcessInfo != nil {
				procCount++
			}
			chainCount += len(c.ChainList)
		}
	}
	out.Connections = make([]model.ConnectionRow, n)
	conns := make([]daemon.Connection, n)
	var procs []daemon.ProcessInfo
	if procCount > 0 {
		procs = make([]daemon.ProcessInfo, procCount)
	}
	var chains []string
	if chainCount > 0 {
		chains = make([]string, chainCount)
	}
	pi, ci := 0, 0
	for i, id := range s.sortedIDs {
		row := s.rows[id]
		if src := row.Connection; src != nil {
			dst := &conns[i]
			*dst = daemon.Connection{
				Id:            src.Id,
				Inbound:       src.Inbound,
				InboundType:   src.InboundType,
				IpVersion:     src.IpVersion,
				Network:       src.Network,
				Source:        src.Source,
				Destination:   src.Destination,
				Domain:        src.Domain,
				Protocol:      src.Protocol,
				User:          src.User,
				FromOutbound:  src.FromOutbound,
				CreatedAt:     src.CreatedAt,
				ClosedAt:      src.ClosedAt,
				Uplink:        src.Uplink,
				Downlink:      src.Downlink,
				UplinkTotal:   src.UplinkTotal,
				DownlinkTotal: src.DownlinkTotal,
				Rule:          src.Rule,
				Outbound:      src.Outbound,
				OutboundType:  src.OutboundType,
			}
			if len(src.ChainList) > 0 {
				end := ci + len(src.ChainList)
				copy(chains[ci:end], src.ChainList)
				dst.ChainList = chains[ci:end:end]
				ci = end
			}
			if src.ProcessInfo != nil {
				procs[pi] = daemon.ProcessInfo{
					ProcessId:    src.ProcessInfo.ProcessId,
					UserId:       src.ProcessInfo.UserId,
					UserName:     src.ProcessInfo.UserName,
					ProcessPath:  src.ProcessInfo.ProcessPath,
					PackageNames: slices.Clone(src.ProcessInfo.PackageNames),
				}
				dst.ProcessInfo = &procs[pi]
				pi++
			}
			row.Connection = dst
		}
		out.Connections[i] = row
	}
	return out
}
