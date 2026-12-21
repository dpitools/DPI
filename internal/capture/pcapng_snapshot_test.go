package capture_test

import (
	"encoding/binary"
	"medodpi/internal/capture"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func simplePacketSection(order binary.ByteOrder, snaplen, original, captured uint32) []byte {
	section := make([]byte, 28)
	order.PutUint32(section, 0x0a0d0d0a)
	order.PutUint32(section[4:], 28)
	order.PutUint32(section[8:], 0x1a2b3c4d)
	order.PutUint16(section[12:], 1)
	order.PutUint64(section[16:], ^uint64(0))
	order.PutUint32(section[24:], 28)
	iface := make([]byte, 20)
	order.PutUint32(iface, 1)
	order.PutUint32(iface[4:], 20)
	order.PutUint16(iface[8:], 1) // Ethernet
	order.PutUint32(iface[12:], snaplen)
	order.PutUint32(iface[16:], 20)
	size := 16 + ((captured + 3) &^ 3)
	packet := make([]byte, size)
	order.PutUint32(packet, 3)
	order.PutUint32(packet[4:], size)
	order.PutUint32(packet[8:], original)
	order.PutUint32(packet[size-4:], size)
	return append(append(section, iface...), packet...)
}

func TestSimplePacketSnapshotTruncationImports(t *testing.T) {
	for _, order := range []struct {
		name  string
		value binary.ByteOrder
	}{{"little", binary.LittleEndian}, {"big", binary.BigEndian}} {
		for _, original := range []uint32{1514, 2 << 20} {
			t.Run(order.name+"/"+strconv.Itoa(int(original)), func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "snapshot.pcapng")
				if err := os.WriteFile(path, simplePacketSection(order.value, 61, original, 61), 0600); err != nil {
					t.Fatal(err)
				}
				m := capture.New(dir)
				defer m.Close()
				if err := m.Import(path, "snapshot.pcapng"); err != nil {
					t.Fatalf("valid snapshot-truncated packet rejected: %v", err)
				}
				p := m.Packet(1)
				if p == nil || p.CaptureLength != 61 || p.Length != int(original) || !p.Truncated {
					t.Fatalf("snapshot lengths not preserved: %+v", p)
				}
			})
		}
	}
}

func TestSimplePacketSnapshotValidationResetsEachSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sections.pcapng")
	first := simplePacketSection(binary.LittleEndian, 61, 1514, 61)
	second := simplePacketSection(binary.BigEndian, 128, 1514, 61)
	if err := os.WriteFile(path, append(first, second...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := capture.ValidateFile(path); err == nil {
		t.Fatal("truncated second section accepted using first section's snapshot length")
	}
}

func TestSimplePacketRejectsMissingDataAndExcessiveAllocation(t *testing.T) {
	for _, data := range [][]byte{
		simplePacketSection(binary.LittleEndian, 0, 1514, 61),
		simplePacketSection(binary.LittleEndian, 128, 1514, 61),
		simplePacketSection(binary.LittleEndian, 0, 2<<20, 2<<20),
	} {
		path := filepath.Join(t.TempDir(), "bad.pcapng")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := capture.ValidateFile(path); err == nil {
			t.Fatal("missing data or excessive allocation accepted")
		}
	}
}
