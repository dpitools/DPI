//go:build linux

package laboratory

import (
	"bytes"
	"net"
	"testing"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

func TestBuildMethod1ProbeUsesObservedWindowAndFixedLabPath(t *testing.T) {
	payload := []byte("CONTROLLED-DECOY")
	data, sequence, err := buildMethod1Probe(41000, 1001, 5001, 16384, 2, payload)
	if err != nil {
		t.Fatal(err)
	}
	packet := gopacket.NewPacket(data, layers.LayerTypeIPv4, gopacket.Default)
	ip, ok := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	if !ok {
		t.Fatal("probe lacks IPv4")
	}
	tcp, ok := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok {
		t.Fatal("probe lacks TCP")
	}
	if !ip.SrcIP.Equal(net.ParseIP(method1LabClient)) || !ip.DstIP.Equal(net.ParseIP(method1LabServer)) {
		t.Fatalf("probe escaped the fixed controlled lab addresses: %s -> %s", ip.SrcIP, ip.DstIP)
	}
	if sequence != 1001+(16384<<2) || tcp.Seq != sequence || tcp.Ack != 5001 || tcp.SrcPort != 41000 || tcp.DstPort != method1LabPort || !tcp.ACK || !tcp.PSH || !bytes.Equal(tcp.Payload, payload) {
		t.Fatalf("unexpected Method 1 probe: seq=%d tcp=%+v", sequence, tcp)
	}
}

func TestBuildMethod1ProbeRejectsUnsafeParameters(t *testing.T) {
	for _, test := range []struct {
		port    uint16
		window  uint16
		scale   uint8
		payload []byte
	}{{0, 1, 0, []byte("x")}, {41000, 0, 0, []byte("x")}, {41000, 1, 15, []byte("x")}, {41000, 1, 0, nil}} {
		if _, _, err := buildMethod1Probe(test.port, 1001, 5001, test.window, test.scale, test.payload); err == nil {
			t.Fatalf("unsafe probe parameters accepted: %+v", test)
		}
	}
}
