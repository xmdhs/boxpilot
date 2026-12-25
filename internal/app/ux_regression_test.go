package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/gen/daemon"
)

func assertCleanReactive(t *testing.T, tt *ui.Tester) {
	t.Helper()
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

func TestCoreDownloadProgressDoesNotRebuildShellServiceOrProfiles(t *testing.T) {
	t.Run("core service card and toolbar", func(t *testing.T) {
		a := fixture(t)
		a.core.state.URL = "http://127.0.0.1:9090"
		a.page.Set("core")
		tt := ui.NewTester(a.view, 1140, 780)
		defer tt.Close()

		const target = "http://127.0.0.1:9090"
		rect, ok := tt.Find(target)
		if !ok {
			t.Fatalf("API URL %q not found: %q", target, tt.Texts())
		}
		midY := rect.Y + rect.H/2
		tt.Drag(ui.Point{X: rect.X + 1, Y: midY}, ui.Point{X: rect.X + rect.W - 1, Y: midY})
		tt.SetClipboard("")
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); got != target {
			t.Fatalf("initial copy got %q, want %q", got, target)
		}

		madeBefore := tt.Stats().Made
		a.core.downloadDone = 512 * 1024
		a.core.downloadTotal = 1024 * 1024
		a.touchCore()
		tt.Frame()

		if got := tt.Stats().Made; got != madeBefore {
			t.Fatalf("core service/toolbar rebuilt on download tick: nodes made %d -> %d", madeBefore, got)
		}
		tt.SetClipboard("")
		tt.Key(ui.Cmd, ui.KeyC)
		if got := tt.Clipboard(); got != target {
			t.Fatalf("API URL selection lost on download tick: copied %q, want %q", got, target)
		}
		assertCleanReactive(t, tt)
	})

	t.Run("overview profiles list and toolbar", func(t *testing.T) {
		a := fixture(t)
		a.core.profiles = []core.Profile{{ID: "prof-1", Name: "Home", Type: "local"}}
		a.page.Set("overview")
		tt := ui.NewTester(a.view, 1140, 780)
		defer tt.Close()

		madeBefore := tt.Stats().Made
		a.core.downloadDone = 256 * 1024
		a.core.downloadTotal = 1024 * 1024
		a.touchCore()
		tt.Frame()

		if got := tt.Stats().Made; got != madeBefore {
			t.Fatalf("overview profile rows/toolbar rebuilt on download tick: nodes made %d -> %d", madeBefore, got)
		}
		assertCleanReactive(t, tt)
	})
}

func TestToolsModeSegmentedAndSelectionSurvivesProgress(t *testing.T) {
	a := fixture(t)
	a.page.Set("tools")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	if err := tt.Click("STUN Test"); err != nil {
		t.Fatal(err)
	}
	if got := a.toolState.mode.Peek(); got != "stun" {
		t.Fatalf("mode = %q, want stun", got)
	}
	if err := tt.Click("Network Quality"); err != nil {
		t.Fatal(err)
	}
	if got := a.toolState.mode.Peek(); got != "quality" {
		t.Fatalf("mode = %q, want quality", got)
	}

	a.toolState.quality = &daemon.NetworkQualityTestProgress{
		IdleLatencyMs:    25,
		DownloadCapacity: 10_000_000,
		UploadCapacity:   5_000_000,
		DownloadRPM:      120,
		UploadRPM:        90,
		ElapsedMs:        1200,
	}
	a.touchTools()
	tt.Frame()

	const target = "25 ms"
	rect, ok := tt.Find(target)
	if !ok {
		t.Fatalf("idle latency %q not found: %q", target, tt.Texts())
	}
	midY := rect.Y + rect.H/2
	tt.Drag(ui.Point{X: rect.X + 1, Y: midY}, ui.Point{X: rect.X + rect.W - 1, Y: midY})
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != target {
		t.Fatalf("initial copy got %q, want %q", got, target)
	}

	madeBefore := tt.Stats().Made
	a.toolState.quality = &daemon.NetworkQualityTestProgress{
		IdleLatencyMs:    25,
		DownloadCapacity: 20_000_000,
		UploadCapacity:   8_000_000,
		DownloadRPM:      150,
		UploadRPM:        110,
		ElapsedMs:        2500,
	}
	a.touchTools()
	tt.Frame()

	if got := tt.Stats().Made; got != madeBefore {
		t.Fatalf("tools result card rebuilt on progress update: nodes made %d -> %d", madeBefore, got)
	}
	if !tt.HasText("2.5 s") {
		t.Fatalf("updated elapsed time not rendered: %q", tt.Texts())
	}
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != target {
		t.Fatalf("tools selection lost after progress update: copied %q, want %q", got, target)
	}
	assertCleanReactive(t, tt)
}

func TestLogsCrossRowSelection(t *testing.T) {
	a := fixture(t)
	a.page.Set("logs")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	r1, ok := tt.Find("Started local API")
	if !ok {
		t.Fatal("first log row not found")
	}
	r2, ok := tt.Find("网络连接重试")
	if !ok {
		t.Fatal("second log row not found")
	}
	tt.Drag(ui.Point{X: r1.X + 2, Y: r1.Y + r1.H/2}, ui.Point{X: r2.X + r2.W - 2, Y: r2.Y + r2.H/2})
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	got := tt.Clipboard()
	if !strings.Contains(got, "Started local API") || !strings.Contains(got, "网络连接重试") {
		t.Fatalf("cross-row log selection failed: copied %q", got)
	}
	assertCleanReactive(t, tt)
}

func TestCoreOutputLogsScrollable(t *testing.T) {
	a := fixture(t)
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, "sing-box output line")
	}
	a.core.state.Output = strings.Join(lines, "\n")
	a.page.Set("core")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	if !tt.HasText("sing-box output line") {
		t.Fatalf("core output not rendered: %q", tt.Texts())
	}
	assertCleanReactive(t, tt)
}

func TestCardManagerToggleDisablesCard(t *testing.T) {
	a := fixture(t)
	a.page.Set("overview")
	tt := ui.NewTester(a.view, 1140, 780)
	defer tt.Close()

	if err := tt.Click("Dashboard Items"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)

	if err := tt.Click("Upload"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if !includes(a.settings.Peek().DisabledCards, "upload") {
		t.Fatalf("upload card was not disabled: %v", a.settings.Peek().DisabledCards)
	}
	assertCleanReactive(t, tt)
}
