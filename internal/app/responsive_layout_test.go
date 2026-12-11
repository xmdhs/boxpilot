package app

import (
	"errors"
	"fmt"
	"github.com/xmdhs/boxpilot/locales"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/storage"
)

func layoutControl(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, width, height float32) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok || info.Offscreen || !serverFormContains(ui.Rect{W: width, H: height}, info.Bounds) {
		t.Fatalf("control outside viewport: role=%v name=%q info=%+v", role, name, info)
	}
	return info
}

func TestNarrowPageActionsAndConnectionFilters(t *testing.T) {
	for _, language := range []string{"en", "zh-Hans"} {
		for _, width := range []int{480, 720, 721, 820, 1140} {
			t.Run(fmt.Sprintf("%s/%d", language, width), func(t *testing.T) {
				a := fixture(t)
				a.settings.Update(func(s *storage.Settings) { s.Language = language })
				a.page.Set("logs")
				tt := ui.NewTester(a.view, float32(width), 640)
				for _, name := range []string{locales.In(a.language()).PauseUpdates(), locales.In(a.language()).CopyLogs(), locales.In(a.language()).ClearLogs()} {
					layoutControl(t, tt, ui.RoleButton, name, float32(width), 640)
				}
				if width <= int(compactBreakpoint) {
					if err := tt.Click(locales.In(a.language()).ToggleNavigation()); err != nil {
						t.Fatal(err)
					}
					tt.Frame()
				}
				layoutControl(t, tt, ui.RolePopUpButton, locales.In(a.language()).Servers(), float32(width), 640)
				if width <= int(compactBreakpoint) {
					tt.Key(0, ui.KeyEscape)
					tt.Frame()
				}
				a.page.Set("connections")
				tt.Frame()
				search := layoutControl(t, tt, ui.RoleTextField, locales.In(a.language()).Search(), float32(width), 640)
				filter := layoutControl(t, tt, ui.RolePopUpButton, locales.In(a.language()).State(), float32(width), 640)
				layoutControl(t, tt, ui.RolePopUpButton, locales.In(a.language()).SortBy(), float32(width), 640)
				if narrowPageWidth := float32(width) - 2*pagePadding; width > int(compactBreakpoint) {
					narrowPageWidth -= sidebarWidth
					if narrowPageWidth < actionBreakpoint && filter.Bounds.Y < search.Bounds.Y+search.Bounds.H {
						t.Fatal("narrow filters were not moved below search")
					}
				} else if narrowPageWidth < actionBreakpoint && filter.Bounds.Y < search.Bounds.Y+search.Bounds.H {
					t.Fatal("narrow filters were not moved below search")
				}
			})
		}
	}
}

func TestActivateForStartDoesNotNavigateToCore(t *testing.T) {
	a := fixture(t)
	a.page.Set("overview")
	a.core.state = core.State{Phase: "stopped"}
	a.activateForStart(localID)
	if a.page.Peek() != "overview" {
		t.Fatalf("starting the local core navigated away from overview: %q", a.page.Peek())
	}
}

func TestProfilesAreManagedFromOverviewInsteadOfCorePage(t *testing.T) {
	a := fixture(t)
	a.core.profiles = []core.Profile{{ID: "home-profile", Name: "Home profile", Type: "local"}}
	a.settings.Update(func(s *storage.Settings) { s.ProfileID = "home-profile" })
	tt := ui.NewTester(a.view, 1140, 900)
	if !tt.HasText("Home profile") || !tt.HasText(locales.In(a.language()).NewProfile()) {
		t.Fatal("overview does not show profile management")
	}
	a.page.Set("core")
	tt.Frame()
	if tt.HasText("Home profile") {
		t.Fatal("core page still shows profiles in the old location")
	}
}

func TestOverviewOmitsOnboardingAndStartStaysOnOverview(t *testing.T) {
	for _, language := range []string{"zh-Hans", "en"} {
		t.Run(language, func(t *testing.T) {
			for _, width := range []int{480, 1140} {
				t.Run(fmt.Sprint(width), func(t *testing.T) {
					a := fixture(t)
					a.settings.Update(func(s *storage.Settings) { s.Language = language })
					a.settings.Update(func(s *storage.Settings) { s.Servers = nil })
					a.core.profiles = nil
					a.core.state = core.State{Phase: "stopped"}
					a.manager = core.NewManager(t.TempDir(), nil)
					tt := ui.NewTester(a.view, float32(width), 640)
					for _, text := range []string{
						locales.In(a.language()).GetStartedWithBoxPilot(),
						locales.In(a.language()).ConnectToARemoteServer(),
						locales.In(a.language()).SetUpALocalCore(),
					} {
						if tt.HasText(text) {
							t.Fatalf("setup guidance or shortcut remains on overview: %q", text)
						}
					}
					start := locales.In(a.language()).Start()
					layoutControl(t, tt, ui.RoleButton, start, float32(width), 640)
					if err := tt.Click(start); err != nil {
						t.Fatal(err)
					}
					if a.page.Peek() != "overview" {
						t.Fatalf("start action navigated away from overview: %q", a.page.Peek())
					}
				})
			}
		})
	}
}

func TestOverviewCardsUseVersion003CardBasis(t *testing.T) {
	for _, tc := range []struct {
		width   int
		columns int
	}{{480, 1}, {720, 2}, {721, 1}, {820, 1}, {1140, 2}} {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			a := fixture(t)
			a.settings.Update(func(s *storage.Settings) {
				s.Servers = []storage.Server{{ID: "remote", Name: "Remote", URL: "https://example.com"}}
			})
			tt := ui.NewTester(a.view, float32(tc.width), 1000)
			upload, ok := tt.Find("Dashboard card: Upload")
			if !ok || upload.W <= 0 {
				t.Fatal("missing upload card")
			}
			download, ok := tt.Find("Dashboard card: Download")
			if !ok || download.W <= 0 {
				t.Fatal("missing download card")
			}
			if !serverFormContains(ui.Rect{W: float32(tc.width), H: 1000}, upload) || !serverFormContains(ui.Rect{W: float32(tc.width), H: 1000}, download) {
				t.Fatalf("cards overflow: upload=%+v download=%+v", upload, download)
			}
			sameRow := upload.Y == download.Y
			if sameRow != (tc.columns == 2) {
				t.Fatalf("wrong column count: want=%d upload=%+v download=%+v", tc.columns, upload, download)
			}
			if tc.columns == 2 && (upload.W < overviewCardWidth || download.W < overviewCardWidth) {
				t.Fatal("two-column cards became narrower than their minimum")
			}
		})
	}
}

func TestGroupsWrapWithinTheirContainer(t *testing.T) {
	for _, width := range []int{480, 720, 721, 820, 1140} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := fixture(t)
			a.page.Set("groups")
			tt := ui.NewTester(a.view, float32(width), 780)
			for _, name := range []string{"Tokyo", "Singapore", "Direct"} {
				item := layoutControl(t, tt, ui.RoleButton, name, float32(width), 780)
				if item.Bounds.W < groupItemMinWidth(float32(width)) {
					t.Fatalf("node narrower than its minimum: %+v", item.Bounds)
				}
			}
		})
	}
}

func TestRemoteProfileDialogExplainsFieldsAndFitsContent(t *testing.T) {
	a := fixture(t)
	d := newProfileDraft("remote")
	d.name.Set("Remote profile")
	d.remoteURL.Set("https://example.com/config.json")
	a.openProfileDraft(d)
	tt := ui.NewTester(a.profileForm, 900, 780)
	dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
	if !ok || dialog.Bounds.H >= 560 {
		t.Fatalf("remote profile dialog should fit its contents: %+v", dialog.Bounds)
	}
	for _, label := range []string{
		locales.In(a.language()).LocalDisplayName(),
		locales.In(a.language()).RemoteProfileURL(),
	} {
		if !tt.HasText(label) {
			t.Fatalf("remote profile field description is not visible: %q", label)
		}
	}
}

func TestProfileSelectionDoesNotChangeRunningProfile(t *testing.T) {
	for _, language := range []string{"en", "zh-Hans"} {
		t.Run(language, func(t *testing.T) {
			a := fixture(t)
			a.settings.Update(func(s *storage.Settings) { s.Language = language })
			a.palette = makePalette(false, "blue")
			a.core.profiles = []core.Profile{{ID: "running", Name: "Running config", Type: "remote"}, {ID: "next", Name: "Next config", Type: "local"}}
			a.core.profileID = "running"
			a.settings.Update(func(s *storage.Settings) { s.ProfileID = "running" })
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(a.palette.theme)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20)).Children(func() {
					for _, p := range a.core.profiles {
						a.profileRow(p)
					}
				})
			}, 480, 600)
			selectName := locales.In(a.language()).SelectProfile() + ": Next config"
			if err := tt.Click(selectName); err != nil {
				t.Fatal(err)
			}
			if a.settings.Peek().ProfileID != "next" || a.core.profileID != "running" || a.runningProfileName() != "Running config" {
				t.Fatal("selection replaced the actual running profile")
			}
			if a.dialog.errorOpen.Peek() {
				t.Fatal("selecting a profile displayed a notification")
			}
			if !tt.HasText(locales.In(a.language()).Running()) || !tt.HasText(locales.In(a.language()).SelectedNextStart()) {
				t.Fatal("running and pending selections are not distinguished")
			}
			for _, p := range a.core.profiles {
				layoutControl(t, tt, ui.RoleMenuButton, locales.In(a.language()).ProfileActions()+": "+p.Name, 480, 600)
			}
			if err := tt.Click(locales.In(a.language()).ProfileActions() + ": Running config"); err != nil {
				t.Fatal(err)
			}
			if item, ok := tt.AccessByRole(ui.RoleMenuItem, locales.In(a.language()).DeleteProfile()); !ok || !item.Disabled {
				t.Fatalf("running configuration can be deleted: ok=%t item=%+v", ok, item)
			}
			tt.Key(0, ui.KeyEscape)
			if err := tt.Click(locales.In(a.language()).ProfileActions() + ": Next config"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click(locales.In(a.language()).DeleteProfile()); err != nil {
				t.Fatal(err)
			}
			if !a.dialog.confirmOpen.Peek() || a.dialog.confirmMessage != "Next config" {
				t.Fatal("delete did not require confirmation")
			}
		})
	}
}

func TestDeleteProfileRechecksActualRun(t *testing.T) {
	a := fixture(t)
	p := core.Profile{ID: "profile", Name: "Config"}
	a.core.state.Phase = "stopped"
	a.deleteProfile(p)
	if !a.dialog.confirmOpen.Peek() {
		t.Fatal("missing confirmation")
	}
	a.core.state.Phase, a.core.profileID = "running", p.ID
	a.settings.Update(func(s *storage.Settings) { s.ProfileID = "another" })
	a.dialog.confirmAction()
	if !a.dialog.errorOpen.Peek() || a.busy["delete-profile"] {
		t.Fatal("stale confirmation deleted running profile")
	}
}

func TestCoreManagementCollapsesWithoutHidingDownload(t *testing.T) {
	a := fixture(t)
	a.palette = makePalette(false, "blue")
	a.settings.Update(func(s *storage.Settings) { s.CorePath = "/test/sing-box" })
	a.core.managerOpen.Set(false)
	tt := ui.NewTester(func() { c := ui.Current(); c.SetTheme(a.palette.theme); a.coreManagementCard() }, 480, 600)
	if tt.HasText("Existing binary path") {
		t.Fatal("advanced settings were not collapsed")
	}
	if err := tt.Click("Executable & releases"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Existing binary path") {
		t.Fatal("advanced settings did not open")
	}
	if err := tt.Click("Executable & releases"); err != nil {
		t.Fatal(err)
	}
	a.busy["install"] = true
	canceled := false
	a.jobs["install"] = func() { canceled = true }
	a.touchBusy()
	tt.Frame()
	layoutControl(t, tt, ui.RoleButton, "Cancel download", 480, 600)
	if err := tt.Click("Cancel download"); err != nil || !canceled {
		t.Fatalf("cancel inaccessible: %v", err)
	}
}

func TestLogCopyFeedbackReportsFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			a := fixture(t)
			a.page.Set("logs")
			a.logState.query.Set("Started")
			tt := ui.NewTester(a.view, 480, 640)
			if fail {
				tt.FailClipboard(errors.New("clipboard busy"))
			}
			if err := tt.Click("Copy logs"); err != nil {
				t.Fatal(err)
			}
			if fail {
				if !a.dialog.errorOpen.Peek() {
					t.Fatal("failed copy displayed success")
				}
			} else if a.dialog.errorOpen.Peek() || !strings.Contains(tt.Clipboard(), "Started local API") || strings.Contains(tt.Clipboard(), "网络") {
				t.Fatalf("copy should complete silently with filtered content: clipboard=%q", tt.Clipboard())
			}
		})
	}
}

func TestPageScrollbarsFlushWithWindowAndClearOfContent(t *testing.T) {
	const width, height = float32(1140), float32(640)
	a := fixture(t)
	a.page.Set("overview")
	tt := ui.NewTester(a.view, width, height)

	findFlushScroll := func() (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleScroll && info.Bounds.X+info.Bounds.W >= width-0.5 && info.Bounds.Y+info.Bounds.H >= height-0.5 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}

	if _, ok := findFlushScroll(); !ok {
		t.Fatal("overview scroll container is not flush with window right/bottom edges")
	}

	verText := a.snapshot.Peek().Version
	ver, ok := tt.AccessByRole(ui.RoleText, verText)
	if !ok {
		t.Fatal("overview version text not found")
	}
	if verRight := ver.Bounds.X + ver.Bounds.W; verRight > width-pagePadding+1 {
		t.Fatalf("version text right edge = %.1f overlaps scrollbar gutter (max %.1f)", verRight, width-pagePadding)
	}

	for _, page := range []string{"groups", "tools", "core", "settings"} {
		a.page.Set(page)
		tt.Frame()
		if _, ok := findFlushScroll(); !ok {
			t.Fatalf("page %q scroll container is not flush with window right/bottom edges", page)
		}
	}
}
