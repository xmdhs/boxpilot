package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/api"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
	"github.com/xmdhs/boxpilot/internal/model"
	"github.com/xmdhs/boxpilot/internal/storage"
	"google.golang.org/protobuf/proto"
)

func cloneConnectionSnapshot(base api.Snapshot, uplinkRate, downlinkRate, uplinkTotal, downlinkTotal uint64, closedAt int64) api.Snapshot {
	next := base
	// Allocate a fresh *daemon.Connection on every snapshot, matching api.cache.snapshot().
	connCopy := proto.Clone(base.Connections[0].Connection).(*daemon.Connection)
	next.Connections = []model.ConnectionRow{{
		Connection:    connCopy,
		UplinkRate:    uplinkRate,
		DownlinkRate:  downlinkRate,
		UplinkTotal:   uplinkTotal,
		DownlinkTotal: downlinkTotal,
		ClosedAt:      closedAt,
	}}
	return next
}

func TestConnectionsListUpdatesInPlaceWithoutRebuild(t *testing.T) {
	a := fixture(t)
	a.page.Set("connections")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	rect, ok := tt.Find("connection-1")
	if !ok {
		t.Fatal("connection-1 row not found")
	}
	// Sample a blank background pixel near the top-right padding of the card.
	sampleX := int(rect.X + rect.W - 6)
	sampleY := int(rect.Y + 6)
	idleColor := tt.Image().RGBAAt(sampleX, sampleY)

	if err := tt.Hover("connection-1"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	hoverColor := tt.Image().RGBAAt(sampleX, sampleY)
	if hoverColor == idleColor {
		t.Fatalf("expected hover background to differ from idle color %v", idleColor)
	}

	madeBefore := tt.Stats().Made

	// Push a snapshot with a freshly allocated *daemon.Connection and updated rates/totals.
	updated := cloneConnectionSnapshot(a.snapshot.Peek(), 8000, 16000, 32000, 64000, 0)
	a.snapshot.Set(updated)
	tt.Frame()

	if got := tt.Stats().Made; got != madeBefore {
		t.Fatalf("connection row was rebuilt on snapshot update: nodes made %d -> %d", madeBefore, got)
	}
	if afterColor := tt.Image().RGBAAt(sampleX, sampleY); afterColor != hoverColor {
		t.Fatalf("hover background flickered on snapshot update: got %v, want %v (idle=%v)", afterColor, hoverColor, idleColor)
	}
	for _, want := range []string{"8 KB/s", "16 KB/s", "32 KB", "64 KB"} {
		if !tt.HasText(want) {
			t.Fatalf("updated metric %q not rendered: %q", want, tt.Texts())
		}
	}

	// Switch filter to "all" and close the connection; status pill should update in place.
	a.settings.Update(func(st *storage.Settings) { st.ConnectionFilter = "all" })
	tt.Frame()
	madeBeforeClose := tt.Stats().Made
	closedSnap := cloneConnectionSnapshot(a.snapshot.Peek(), 0, 0, 32000, 64000, time.Now().UnixMilli())
	a.snapshot.Set(closedSnap)
	tt.Frame()
	if got := tt.Stats().Made; got != madeBeforeClose {
		t.Fatalf("connection row rebuilt when closing: nodes made %d -> %d", madeBeforeClose, got)
	}
	if !tt.HasText("Closed") {
		t.Fatalf("closed status pill not updated: %q", tt.Texts())
	}

	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("owned writes: %v", got)
	}
}

func TestConnectionDetailPreservesTextSelectionOnUpdate(t *testing.T) {
	a := fixture(t)
	a.page.Set("connections")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	if err := tt.Click("connection-1"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)

	const target = "93.184.216.34:443"
	rect, ok := tt.Find(target)
	if !ok {
		t.Fatalf("detail metadata %q not found: %q", target, tt.Texts())
	}
	midY := rect.Y + rect.H/2
	tt.Drag(ui.Point{X: rect.X + 1, Y: midY}, ui.Point{X: rect.X + rect.W - 1, Y: midY})
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != target {
		t.Fatalf("initial copy got %q, want %q", got, target)
	}

	madeBefore := tt.Stats().Made

	// Push a snapshot update while the detail drawer is open and text is selected.
	updated := cloneConnectionSnapshot(a.snapshot.Peek(), 8000, 16000, 32000, 64000, 0)
	a.snapshot.Set(updated)
	tt.Frame()

	if got := tt.Stats().Made; got != madeBefore {
		t.Fatalf("detail drawer rebuilt on snapshot update: nodes made %d -> %d", madeBefore, got)
	}
	for _, want := range []string{"32 KB", "64 KB"} {
		if !tt.HasText(want) {
			t.Fatalf("updated detail traffic %q not rendered: %q", want, tt.Texts())
		}
	}

	// Copy again without re-selecting: selection must survive the snapshot update.
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != target {
		t.Fatalf("selection lost after snapshot update: copied %q, want %q", got, target)
	}

	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) > 0 {
		t.Fatalf("owned writes: %v", got)
	}
}
