package capture_test

import (
	"bytes"
	"errors"
	"io"
	"medodpi/internal/capture"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
)

func TestPCAPMissingPacketBodyIsTruncation(t *testing.T) {
	var data bytes.Buffer
	writer := pcapgo.NewWriter(&data)
	if err := writer.WriteFileHeader(65535, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	if err := writer.WritePacket(gopacket.CaptureInfo{CaptureLength: 4, Length: 4}, []byte{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	truncated := data.Bytes()[:data.Len()-4]
	reader, err := capture.NewReader(bytes.NewReader(truncated))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := reader.Read(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("missing packet data reported as %v", err)
	}
	m, _ := auditCapture(t)
	previous := m.Status()
	path := filepath.Join(t.TempDir(), "missing-packet-body.pcap")
	if err := os.WriteFile(path, truncated, 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Import(path, "truncated.pcap"); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated import accepted: %v", err)
	}
	if status := m.Status(); status.FileID != previous.FileID || status.Packets != previous.Packets {
		t.Fatalf("truncated import replaced previous capture: %+v", status)
	}
}
