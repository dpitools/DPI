package capture

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func TestCaptureReadinessRequiresRealPCAPHeader(t *testing.T) {
	manager := New(t.TempDir())
	manager.ready = make(chan struct{})
	manager.done = make(chan struct{})
	manager.stats.State = "capturing"
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if manager.WaitReady(ctx) == nil {
		t.Fatal("process state alone marked capture ready")
	}
	var wire, archive bytes.Buffer
	writer := pcapgo.NewWriter(&wire)
	if err := writer.WriteFileHeader(65535, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	if err := manager.consumeArchive(&wire, &archive); err != nil {
		t.Fatal(err)
	}
	if err := manager.WaitReady(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := pcapgo.NewReader(&archive); err != nil {
		t.Fatal("ready without durable original header", err)
	}
}
func TestCaptureReadinessRejectsBackendExit(t *testing.T) {
	manager := New(t.TempDir())
	manager.ready = make(chan struct{})
	manager.done = make(chan struct{})
	manager.stats.State = "error"
	manager.stats.Error = "permission denied"
	close(manager.done)
	if manager.WaitReady(context.Background()) == nil {
		t.Fatal("failed backend allowed transmission")
	}
	var archive bytes.Buffer
	if manager.consumeArchive(bytes.NewReader([]byte("not a capture")), &archive) == nil {
		t.Fatal("invalid header accepted")
	}
	select {
	case <-manager.ready:
		t.Fatal("invalid capture marked ready")
	default:
	}
}
