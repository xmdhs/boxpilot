package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/gen/daemon/daemonconnect"
	"github.com/xmdhs/boxpilot/internal/model"
	"google.golang.org/protobuf/types/known/emptypb"
)

type trayMockHandler struct {
	daemonconnect.UnimplementedStartedServiceHandler
	mu       sync.Mutex
	selected []string
	tested   []string
}

func (h *trayMockHandler) GetVersion(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[daemon.Version], error) {
	return connect.NewResponse(&daemon.Version{Version: "1.14.4", ApiVersion: 4}), nil
}

func (h *trayMockHandler) SelectOutbound(_ context.Context, req *connect.Request[daemon.SelectOutboundRequest]) (*connect.Response[emptypb.Empty], error) {
	h.mu.Lock()
	h.selected = append(h.selected, req.Msg.GetGroupTag()+":"+req.Msg.GetOutboundTag())
	h.mu.Unlock()
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (h *trayMockHandler) URLTest(_ context.Context, req *connect.Request[daemon.URLTestRequest]) (*connect.Response[emptypb.Empty], error) {
	h.mu.Lock()
	h.tested = append(h.tested, req.Msg.GetOutboundTag())
	h.mu.Unlock()
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func TestTraySuspendKeepsGroupCacheAndRunsOnDemandRPC(t *testing.T) {
	handler := &trayMockHandler{}
	mux := http.NewServeMux()
	path, h := daemonconnect.NewStartedServiceHandler(handler)
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := fixture(t)
	var mainMu sync.Mutex
	a.dispatchMain = func(fn func()) {
		mainMu.Lock()
		defer mainMu.Unlock()
		fn()
	}

	canceled := false
	c, err := api.New(api.Server{ID: "remote-1", Name: "Remote", URL: srv.URL}, "en")
	if err != nil {
		t.Fatal(err)
	}
	a.client = c
	a.activeServer = &api.Server{ID: "remote-1", Name: "Remote", URL: srv.URL}
	a.connectionCancel = func() { canceled = true }

	a.suspendConnectionForTray()
	if !canceled {
		t.Fatal("suspendConnectionForTray did not cancel active stream context")
	}
	if a.client != nil {
		t.Fatal("suspendConnectionForTray left long-lived client open")
	}
	if !a.traySuspended {
		t.Fatal("traySuspended should be true after suspend")
	}
	snap := a.snapshot.Peek()
	if snap.Phase != "active" || len(snap.Groups) == 0 {
		t.Fatalf("cached Phase/Groups were lost on suspend: phase=%q groups=%d", snap.Phase, len(snap.Groups))
	}
	if len(snap.Connections) != 0 || len(snap.Logs) != 0 || len(snap.UploadHistory) != 0 || len(snap.DownloadHistory) != 0 {
		t.Fatal("high-frequency buffers were not released on suspend")
	}

	groups := a.trayGroups()
	if len(groups) != 1 || groups[0].Selected != "Tokyo" {
		t.Fatalf("trayGroups() = %+v, want cached Proxy->Tokyo", groups)
	}

	done := make(chan struct{})
	a.trayRPC("tray-select-Proxy", func(ctx context.Context, client *api.Client) error {
		return client.SelectOutbound(ctx, "Proxy", "Singapore")
	}, func() {
		a.updateCachedGroupSelection("Proxy", "Singapore")
		close(done)
	})
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for on-demand trayRPC")
	}
	a.workers.Wait()

	if a.client != nil {
		t.Fatal("on-demand trayRPC should not leave a long-lived client open")
	}
	handler.mu.Lock()
	gotSelected := append([]string(nil), handler.selected...)
	handler.mu.Unlock()
	if len(gotSelected) != 1 || gotSelected[0] != "Proxy:Singapore" {
		t.Fatalf("SelectOutbound calls = %v, want [Proxy:Singapore]", gotSelected)
	}
	if updated := a.trayGroups(); len(updated) != 1 || updated[0].Selected != "Singapore" {
		t.Fatalf("cached selection not updated: %+v", updated)
	}

	// Resuming from tray should re-establish the long-lived client.
	a.resumeConnectionFromTray()
	if a.traySuspended {
		t.Fatal("traySuspended should be false after resume")
	}
	if a.client == nil {
		t.Fatal("resumeConnectionFromTray did not reconnect client")
	}

	// Disconnecting clears activeServer and cached groups.
	a.disconnect()
	a.workers.Wait()
	if a.activeServer != nil {
		t.Fatal("disconnect did not clear activeServer")
	}
	if got := a.trayGroups(); len(got) != 0 {
		t.Fatalf("trayGroups after disconnect = %+v, want empty", got)
	}
}

func TestTrayMenuChangedIgnoresTrafficChurn(t *testing.T) {
	base := api.Snapshot{
		Phase:  "active",
		Status: &daemon.Status{Uplink: 100, Downlink: 200},
		Groups: []*daemon.Group{{
			Tag:        "Proxy",
			Selected:   "Tokyo",
			Selectable: true,
			Items:      []*daemon.GroupItem{{Tag: "Tokyo", UrlTestDelay: 46}},
		}},
	}
	trafficOnly := base
	trafficOnly.Status = &daemon.Status{Uplink: 999, Downlink: 888}
	trafficOnly.UploadHistory = []float64{1, 2, 3}
	if trayMenuChanged(base, trafficOnly) {
		t.Fatal("traffic-only snapshot should not trigger tray menu refresh")
	}

	phaseChanged := base
	phaseChanged.Phase = "error"
	if !trayMenuChanged(base, phaseChanged) {
		t.Fatal("phase change should trigger tray menu refresh")
	}

	selectionChanged := base
	selectionChanged.Groups = []*daemon.Group{{
		Tag:        "Proxy",
		Selected:   "Singapore",
		Selectable: true,
		Items:      []*daemon.GroupItem{{Tag: "Tokyo", UrlTestDelay: 46}},
	}}
	if !trayMenuChanged(base, selectionChanged) {
		t.Fatal("group selection change should trigger tray menu refresh")
	}
}

func TestTraySuspendReleasesNonTrayCachesEvenWhenDisconnected(t *testing.T) {
	a := fixture(t)
	var mainMu sync.Mutex
	a.dispatchMain = func(fn func()) {
		mainMu.Lock()
		defer mainMu.Unlock()
		fn()
	}

	reclaimed := make(chan struct{}, 1)
	a.trayReclaimDelay = 15 * time.Millisecond
	a.reclaimMemory = func() {
		select {
		case reclaimed <- struct{}{}:
		default:
		}
	}

	// Simulate disconnected state with stale UI caches populated.
	a.client = nil
	a.connectionCancel = nil
	a.connectionContext = nil
	a.snapshot.Update(func(s *api.Snapshot) {
		s.Outbounds = []*daemon.GroupItem{{Tag: "Tokyo"}}
		s.Status = &daemon.Status{Uplink: 123, Downlink: 456}
		s.ServiceStatus = &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTED}
		s.Modes = []string{"rule", "global"}
		s.StreamErrors = map[string]string{"logs": "eof"}
	})
	a.logState.frozen = append([]model.LogEntry(nil), a.snapshot.Peek().Logs...)
	a.logState.paused.Set(true)
	a.toolState.quality = &daemon.NetworkQualityTestProgress{DownloadCapacity: 100}
	a.toolState.stun = &daemon.STUNTestProgress{ExternalAddr: "1.2.3.4:5678"}
	a.toolState.err = "stale error"
	a.core.releases = []core.Release{{Version: "1.14.4"}}
	a.core.releaseChoice.Set("1.14.4")
	d := newProfileDraft("local")
	d.content.Set(`{"log":{"level":"info"}}`)
	d.dirty = false
	a.openProfileDraft(d)
	a.dialog.errorText = "stale error text"
	a.dialog.confirmTitle = "stale title"
	a.dialog.confirmMessage = "stale message"
	a.dialog.confirmButtonText = "OK"
	a.dialog.confirmAction = func() {}

	a.suspendConnectionForTray()

	snap := a.snapshot.Peek()
	if snap.Phase != "active" || len(snap.Groups) == 0 {
		t.Fatalf("tray Phase/Groups cache should remain intact: phase=%q groups=%d", snap.Phase, len(snap.Groups))
	}
	if len(snap.Connections) != 0 || len(snap.Logs) != 0 || len(snap.UploadHistory) != 0 || len(snap.DownloadHistory) != 0 ||
		len(snap.Outbounds) != 0 || snap.Status != nil || snap.ServiceStatus != nil || len(snap.Modes) != 0 || len(snap.StreamErrors) != 0 {
		t.Fatalf("non-tray snapshot caches were not released: %+v", snap)
	}
	if len(a.logState.frozen) != 0 || a.logState.paused.Peek() {
		t.Fatal("frozen logs were not released on disconnected tray suspend")
	}
	if a.toolState.quality != nil || a.toolState.stun != nil || a.toolState.err != "" {
		t.Fatal("toolState caches were not released on tray suspend")
	}
	if len(a.core.releases) == 0 || a.core.releaseChoice.Peek() != "1.14.4" {
		t.Fatal("core release metadata should be preserved on tray suspend")
	}
	if a.profile.draft != nil || a.profile.open.Peek() {
		t.Fatal("clean read-only profile draft was not released on tray suspend")
	}
	if a.dialog.errorText != "" || a.dialog.confirmMessage != "" || a.dialog.confirmAction != nil {
		t.Fatal("closed dialog text/action were not cleared on tray suspend")
	}

	select {
	case <-reclaimed:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled tray memory reclamation did not fire")
	}
}

func TestTraySuspendPreservesDirtyProfileDraft(t *testing.T) {
	a := fixture(t)
	a.trayReclaimDelay = time.Hour
	a.reclaimMemory = func() {}
	defer a.cancelTrayMemoryReclaim()

	d := newProfileDraft("local")
	d.content.Set(`{"unsaved":true}`)
	d.dirty = true
	a.openProfileDraft(d)

	a.suspendConnectionForTray()

	if a.profile.draft != d || !a.profile.open.Peek() {
		t.Fatal("dirty profile draft must be preserved across tray suspend")
	}
}

func TestTrayResumeCancelsScheduledMemoryReclaim(t *testing.T) {
	a := fixture(t)
	var mainMu sync.Mutex
	a.dispatchMain = func(fn func()) {
		mainMu.Lock()
		defer mainMu.Unlock()
		fn()
	}

	reclaimed := make(chan struct{}, 1)
	a.trayReclaimDelay = 40 * time.Millisecond
	a.reclaimMemory = func() {
		select {
		case reclaimed <- struct{}{}:
		default:
		}
	}

	a.suspendConnectionForTray()
	a.resumeConnectionFromTray()

	select {
	case <-reclaimed:
		t.Fatal("reclaimMemory should be canceled when resuming from tray")
	case <-time.After(120 * time.Millisecond):
	}
}
