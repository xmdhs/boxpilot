package app

import (
	"errors"
	"github.com/xmdhs/boxpilot/locales"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/xmdhs/boxpilot/internal/core"
	"github.com/xmdhs/boxpilot/internal/storage"
)

func TestCoreReadyCannotReplaceNewerRemoteSelection(t *testing.T) {
	a := fixture(t)
	a.settings.Update(func(s *storage.Settings) { s.ActiveID = "remote-b" })
	a.generation = 8
	client := a.client
	a.coreStarted(core.State{Phase: "running", URL: "http://127.0.0.1:9090", Secret: "test-secret"}, 7)
	if a.client != client || a.settings.Peek().ActiveID != "remote-b" {
		t.Fatal("old core startup replaced the selected remote client")
	}
	a.settings.Update(func(s *storage.Settings) { s.ActiveID = localID })
	a.coreStarted(core.State{Phase: "running", URL: "http://127.0.0.1:9090"}, 7)
	if a.client != client {
		t.Fatal("stale startup generation was accepted")
	}
}
func TestStartingWithoutInstalledCoreOpensInstallationGuide(t *testing.T) {
	a := fixture(t)
	profile, err := core.SaveProfile(a.root, "", "test", core.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	a.profiles = []core.Profile{profile}
	a.settings.Update(func(s *storage.Settings) { s.ProfileID = profile.ID; s.CorePath = "" })
	a.manager = core.NewManager(a.root, nil)
	a.startCore(false)
	if !a.confirmOpen.Peek() {
		t.Fatal("starting without a core did not show an installation prompt")
	}
	if !strings.Contains(a.confirmMessage, locales.In(a.language()).CoreIsNotInstalled()) ||
		a.confirmButtonText != locales.In(a.language()).CoreManagement() {
		t.Fatalf("installation prompt lacks guidance or navigation action: title=%q message=%q button=%q", a.confirmTitle, a.confirmMessage, a.confirmButtonText)
	}
	if a.confirmAction == nil {
		t.Fatal("installation prompt has no action")
	}
	a.confirmAction()
	if a.page.Peek() != "core" || !a.coreManagerOpen.Peek() {
		t.Fatalf("core installation controls not opened: page=%q open=%t", a.page.Peek(), a.coreManagerOpen.Peek())
	}
}

func TestCoreStartDisconnectsOldRemoteImmediately(t *testing.T) {
	a := fixture(t)
	a.settings.Update(func(s *storage.Settings) { s.ActiveID = "remote-a" })
	p, err := core.SaveProfile(a.root, "", "test", core.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	a.profiles = []core.Profile{p}
	a.settings.Update(func(s *storage.Settings) { s.ProfileID = p.ID; s.CorePath = "/nonexistent/boxpilot-test-sing-box" })
	a.manager = core.NewManager(a.root, nil)
	a.coreState = core.State{Phase: "stopped"}
	// The fixture drops main-thread callbacks because this test does not run a UI loop.
	a.startCore(false)
	if a.settings.Peek().ActiveID != localID || a.client != nil {
		t.Fatal("local selection still points to remote client")
	}
}
func TestCredentialJobsAreNotDroppedOnQuickSwitch(t *testing.T) {
	a := fixture(t)
	a.client = nil
	a.connected.Set(false)
	a.settings.Update(func(st *storage.Settings) {
		st.Servers = []storage.Server{{ID: "server-a", Name: "A", URL: "http://127.0.0.1:9091", Remember: "file"}, {ID: "server-b", Name: "B", URL: "http://127.0.0.1:9092", Remember: "file"}}
	})
	for _, s := range a.settings.Peek().Servers {
		if err := storage.SaveSecret(a.root, s.ID, "test-only", s.Remember); err != nil {
			t.Fatal(err)
		}
	}
	a.activate("server-a")
	a.activate("server-b")
	jobs := 0
	for k := range a.busy {
		if strings.HasPrefix(k, "credentials-") {
			jobs++
		}
	}
	if jobs != 2 {
		t.Fatalf("queued credential jobs=%d, want 2", jobs)
	}
}
func TestDeleteServerUsesSavedSecretMode(t *testing.T) {
	a := fixture(t)
	a.client = nil
	a.connected.Set(false)
	a.settings.Update(func(st *storage.Settings) {
		st.Servers = []storage.Server{{ID: "server-a", Name: "A", Remember: "file"}}
	})
	if err := storage.SaveSecret(a.root, "server-a", "stored-plaintext-test", "file"); err != nil {
		t.Fatal(err)
	}
	a.serverID.Set("server-a")
	a.serverRemember.Set("session")
	a.deleteServer()
	a.workers.Wait()
	if _, err := storage.LoadSecret(a.root, "server-a", "file"); !errors.Is(err, storage.ErrSecretNotFound) {
		t.Fatalf("old file credential remains: %v", err)
	}
}
func TestCredentialLoadDisablesSecretEditing(t *testing.T) {
	a := fixture(t)
	a.serverDialog.Set(true)
	a.serverLoading.Set(true)
	a.serverSecret.Set("unchanged")
	tt := ui.NewTester(a.view, 1140, 780)
	access, ok := tt.AccessByRole(ui.RoleTextField, "Secret")
	if !ok || !access.Disabled {
		t.Fatal("secret field remains editable while old credentials load")
	}
	if err := tt.Click("Secret"); err == nil {
		tt.Type("new value")
	}
	if a.serverSecret.Peek() != "unchanged" {
		t.Fatal("disabled secret field changed")
	}
}
func TestSavingProfileLocksEditorAndCannotDismiss(t *testing.T) {
	a := fixture(t)
	a.profileEditor.Set(true)
	a.profileName.Set("Config")
	a.profileContent.Set(core.DefaultConfig())
	a.busy["save-profile"] = true
	tt := ui.NewTester(a.view, 1140, 780)
	for _, label := range []string{"Name", "Configuration"} {
		access, ok := tt.AccessNamed(label)
		if !ok || !access.Disabled {
			t.Fatalf("%s not locked during save", label)
		}
	}
	tt.Key(0, ui.KeyEscape)
	if !a.profileEditor.Peek() {
		t.Fatal("saving editor dismissed via Escape")
	}
	a.closeProfile()
	if !a.profileEditor.Peek() {
		t.Fatal("saving editor dismissed via close action")
	}
}
func TestUnsavedConfigurationConfirmationOnTop(t *testing.T) {
	a := fixture(t)
	a.profileEditor.Set(true)
	a.profileDirty = true
	a.profileName.Set("Config")
	a.profileContent.Set(core.DefaultConfig())
	tt := ui.NewTester(a.view, 1140, 780)
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if !a.confirmOpen.Peek() {
		t.Fatal("missing discard confirmation")
	}
	if err := tt.Click("Discard"); err != nil {
		t.Fatal(err)
	}
	if a.profileEditor.Peek() || a.profileDirty {
		t.Fatal("discard did not close editor")
	}
}
