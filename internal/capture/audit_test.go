package capture_test

import (
	"context"
	"fmt"
	"medodpi/internal/capture"
	"medodpi/internal/experiment"
	"os"
	"path/filepath"
	"testing"
)

func auditCapture(t *testing.T) (*capture.Manager, string) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "valid.pcap")
	frames, err := experiment.Baseline(experiment.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = experiment.WriteCapture(p, frames); err != nil {
		t.Fatal(err)
	}
	m := capture.New(dir)
	t.Cleanup(m.Close)
	if err = m.Import(p, "valid.pcap"); err != nil {
		t.Fatal(err)
	}
	return m, p
}
func TestFailedOrCancelledImportPreservesPreviousSession(t *testing.T) {
	m, path := auditCapture(t)
	before := m.Status()
	bad := filepath.Join(m.Root, "bad.pcap")
	os.WriteFile(bad, []byte("invalid file"), 0600)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, run := range []func() error{
		func() error { return m.Import(bad, "bad.pcap") },
		func() error { return m.ImportContext(ctx, path, "cancelled.pcap") },
		func() error {
			m.OnFile = func(capture.File) error { return fmt.Errorf("disk full") }
			return m.Import(path, "unsaved.pcap")
		},
	} {
		if err := run(); err == nil {
			t.Fatal("expected import failure")
		}
		after := m.Status()
		if after.FileID != before.FileID || after.Packets != before.Packets || after.State != "stopped" || m.Packet(1) == nil {
			t.Fatalf("previous capture lost: %+v", after)
		}
	}
	m.Stop()
}
func TestGlobalPacketOrderAndQualifiedCursor(t *testing.T) {
	m, path := auditCapture(t)
	rows, count, err := m.PacketsOrder("", 0, 1, 2, true)
	if err != nil || count != 4 || len(rows) != 2 || rows[0].Number != 3 || rows[1].Number != 2 {
		t.Fatalf("wrong global page: %v %v", rows, err)
	}
	old := m.Status().FileID
	if err = m.Import(path, "next.pcap"); err != nil {
		t.Fatal(err)
	}
	batch, status, pending, reset := m.PacketBatch(old, 4, 2)
	if !reset || status.FileID == old || len(batch) != 2 || batch[0].Number != 1 || pending != 2 {
		t.Fatal("cursor skipped replacement capture")
	}
	if _, err = m.Snapshot("", map[uint64]bool{1: true, 99999: true}); err == nil {
		t.Fatal("partial explicit selection exported")
	}
	m.Close()
	if err = m.Import(path, "closed.pcap"); err == nil {
		t.Fatal("closed manager accepted import")
	}
}

func TestCaptureStartRejectsUnknownInterfaceWithoutSticking(t *testing.T) {
	m := capture.New(t.TempDir())
	defer m.Close()
	if err := m.Start(capture.Config{Interface: "medodpi-audit-missing-interface"}); err == nil {
		t.Fatal("capture started on an undiscovered interface")
	}
	if status := m.Status(); status.State != "idle" || status.FileID != "" {
		t.Fatalf("failed capture setup left active state: %+v", status)
	}
}
