package vpn

import (
	"context"
	"encoding/json"
	"medodpi/internal/storage"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestVPNHelperProcess(t *testing.T) {
	if os.Getenv("MEDODPI_FAKE_PROVIDER") != "yes" {
		return
	}
	if os.Getenv("MEDODPI_FAKE_MODE") == "wait" {
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}
func fakeManager(t *testing.T, mode string) (*Manager, Profile) {
	t.Helper()
	dir := t.TempDir()
	db, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	m := New(dir, db)
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	m.findExecutable = func(string) string { return exe }
	m.makeCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestVPNHelperProcess$")
		cmd.Env = append(os.Environ(), "MEDODPI_FAKE_PROVIDER=yes", "MEDODPI_FAKE_MODE="+mode)
		return cmd
	}
	t.Cleanup(func() {
		m.Mu.Lock()
		cmds := []*exec.Cmd{}
		for _, c := range m.commands {
			cmds = append(cmds, c)
		}
		m.Mu.Unlock()
		for _, c := range cmds {
			if c.Process != nil {
				_ = c.Process.Kill()
			}
		}
		m.Close()
		db.DB.Close()
	})
	p, e := m.Import("xray", "Fake process only", `{"inbounds":[{"listen":"127.0.0.1"}]}`)
	if e != nil {
		t.Fatal(e)
	}
	return m, p
}
func waitSession(t *testing.T, m *Manager, id, state string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.Mu.Lock()
		got := m.sessions[id].State
		m.Mu.Unlock()
		if got == state {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("session did not reach %s", state)
}
func TestConcurrentConnectAndStoppingProfileCannotBeRemoved(t *testing.T) {
	m, p := fakeManager(t, "wait")
	original := m.makeCommand
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	m.makeCommand = func(c context.Context, n string, a ...string) *exec.Cmd {
		once.Do(func() { close(entered); <-release })
		return original(c, n, a...)
	}
	type answer struct {
		s *Session
		e error
	}
	finished := make(chan answer, 1)
	go func() { s, e := m.Connect(p.ID, true); finished <- answer{s, e} }()
	<-entered
	if _, e := m.Connect(p.ID, true); e == nil {
		t.Fatal("concurrent duplicate connect accepted")
	}
	close(release)
	got := <-finished
	if got.e != nil {
		t.Fatal(got.e)
	}
	if _, e := m.Connect(p.ID, true); e == nil {
		t.Fatal("second active session accepted")
	}
	m.stopCommand = func(*exec.Cmd) error { return nil } // Keep the fake process alive to test STOP_REQUESTED.
	if e := m.Disconnect(got.s.ID, true); e != nil {
		t.Fatal(e)
	}
	if e := m.Remove(p.ID, true); e == nil {
		t.Fatal("stopping profile removed")
	}
	m.Mu.Lock()
	c := m.commands[got.s.ID]
	m.Mu.Unlock()
	_ = c.Process.Kill()
	waitSession(t, m, got.s.ID, "EXITED")
	raw, e := m.Store.Get("vpn_session", got.s.ID)
	if e != nil {
		t.Fatal(e)
	}
	var persisted Session
	json.Unmarshal(raw, &persisted)
	if persisted.State != "EXITED" || persisted.Ended == "" {
		t.Fatalf("terminal state overwritten: %+v", persisted)
	}
	if e = m.Remove(p.ID, true); e != nil {
		t.Fatal(e)
	}
}
func TestFastProviderExitDoesNotLeaveRunningMetadata(t *testing.T) {
	m, p := fakeManager(t, "exit")
	s, e := m.Connect(p.ID, true)
	if e != nil {
		t.Fatal(e)
	}
	waitSession(t, m, s.ID, "EXITED")
	raw, e := m.Store.Get("vpn_session", s.ID)
	if e != nil {
		t.Fatal(e)
	}
	var saved Session
	json.Unmarshal(raw, &saved)
	if saved.State != "EXITED" {
		t.Fatal("initial state overwrote exit")
	}
	m.Close()
	if _, e = m.Connect(p.ID, true); e == nil {
		t.Fatal("closed manager accepted control")
	}
}
func TestWindowsSingletonJSONAndConservativeRouteEvidence(t *testing.T) {
	var rows []map[string]any
	if e := jsonRows(append([]byte{0xef, 0xbb, 0xbf}, []byte(" \r\n{\"Name\":\"Adapter\"} \r\n")...), &rows); e != nil || len(rows) != 1 {
		t.Fatalf("singleton/BOM: %v", e)
	}
	routes := []Route{{Destination: "0.0.0.0/0", Interface: "unknown0", Index: 7}}
	if p := ObservePath("1.2.3.4", "unknown0", routes, []VPNInterface{{Name: "unknown0", Index: 7}}, nil); p.Classification == "DIRECT" {
		t.Fatal("absence of provider proved direct traffic")
	}
	interfaces := []VPNInterface{{Name: "wg0", CaptureID: "capture-guid", Index: 7, ConfirmedTunnel: true}}
	routes[0].Interface = "wg0"
	if p := ObservePath("1.2.3.4", "capture-guid", routes, interfaces, nil); p.Layer != "INNER" {
		t.Fatalf("capture ID not resolved: %+v", p)
	}
	if p := ObservePath("1.2.3.4", "other-capture", routes, interfaces, nil); p.Layer != "UNKNOWN" {
		t.Fatal("unrelated interface classified inner")
	}
}
