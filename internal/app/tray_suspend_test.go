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
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/gen/daemon/daemonconnect"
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
