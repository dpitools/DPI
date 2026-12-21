package vpntransport

import (
	"context"
	"encoding/binary"
	"net"
	"testing"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
)

func transportPacket(t *testing.T, destination string, port uint16, syn, psh bool) []byte {
	t.Helper()
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, SrcIP: net.IPv4(192, 0, 2, 10), DstIP: net.ParseIP(destination).To4(), Protocol: layers.IPProtocolTCP}
	tcp := &layers.TCP{SrcPort: 51000, DstPort: layers.TCPPort(port), Seq: 100, Ack: 200, Window: 4096, ACK: true, PSH: psh, SYN: syn}
	if err := tcp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, tcp, gopacket.Payload([]byte("vpn transport payload"))); err != nil {
		t.Fatal(err)
	}
	return append([]byte(nil), buf.Bytes()...)
}

func TestOuterDecoyPreservesConnectionFieldsAndHasInvalidTCPChecksum(t *testing.T) {
	original := transportPacket(t, "8.8.8.8", 443, false, true)
	candidate, ok, err := method3Decoy(original, 0, "allowed.example")
	if err != nil || !ok {
		t.Fatalf("decoy: %t %v", ok, err)
	}
	if string(candidate[12:36]) != string(original[12:36]) || int(binary.BigEndian.Uint16(candidate[2:4])) != len(candidate) {
		t.Fatal("outer method changed source/destination, sequence, ACK, flags or packet length")
	}
	if packet.Sum(candidate[:20]) != 0 || packet.TCPChecksum(net.IP(candidate[12:16]), net.IP(candidate[16:20]), candidate[20:]) == 0 {
		t.Fatal("expected valid IPv4 checksum and invalid TCP checksum")
	}
	p := gopacket.NewPacket(candidate, layers.LayerTypeIPv4, gopacket.Default)
	tcp := p.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if len(tcp.Payload) < 9 || tcp.Payload[0] != 22 {
		t.Fatal("decoy is not a TLS record")
	}
	hello, err := packet.ParseClientHello(tcp.Payload[9:], 0)
	if err != nil || string(hello.RawSNI) != "allowed.example" {
		t.Fatalf("decoy hostname missing: %v %v", hello, err)
	}
}

func TestMethod3OuterCandidateAndControl(t *testing.T) {
	raw := transportPacket(t, "8.8.8.8", 443, false, true)
	bad, ok, err := method3Candidate(raw, 0)
	if err != nil || !ok {
		t.Fatalf("bad checksum candidate: ok=%t err=%v", ok, err)
	}
	if len(bad) != len(raw) || string(bad[:36]) != string(raw[:36]) || string(bad[38:]) != string(raw[38:]) || binary.BigEndian.Uint16(bad[36:38]) == binary.BigEndian.Uint16(raw[36:38]) {
		t.Fatal("Method 3 must change only the TCP checksum field")
	}
	control, ok, err := method3Candidate(raw, 1)
	if err != nil || !ok || string(control) != string(raw) {
		t.Fatal("valid checksum control must preserve the packet", err)
	}
	for _, packet := range [][]byte{
		transportPacket(t, "8.8.8.8", 443, true, false),
	} {
		if _, ok, err := method3Candidate(packet, 0); err != nil || ok {
			t.Fatal("handshake packet selected as candidate", err)
		}
	}
	if _, ok, err := method3Candidate([]byte{1, 2, 3}, 0); err != nil || ok {
		t.Fatal("unrelated malformed packet selected as candidate", err)
	}
}

func TestTransportQueueMatchesExactIPv4AndPort(t *testing.T) {
	packet := transportPacket(t, "8.8.8.8", 443, false, true)
	if !destinationMatches(packet, net.ParseIP("8.8.8.8"), 443) {
		t.Fatal("exact target packet did not match")
	}
	if destinationMatches(packet, net.ParseIP("1.1.1.1"), 443) || destinationMatches(packet, net.ParseIP("8.8.8.8"), 80) {
		t.Fatal("other destination or port matched")
	}
}

func TestRunnerRejectsUnconfirmedAndUnsupportedBeforePlatform(t *testing.T) {
	r := New()
	if _, err := r.Start(context.Background(), Config{Method: 3, Variant: 0, Target: "8.8.8.8", Port: 443}); err == nil {
		t.Fatal("unconfirmed experiment started")
	}
	if _, err := r.Start(context.Background(), Config{Method: 3, Variant: 2, Target: "8.8.8.8", Port: 443, Confirmed: true}); err == nil {
		t.Fatal("Linux repaired IPv4 checksum variant exposed as working")
	}
	if _, err := r.Start(context.Background(), Config{Method: 3, Variant: 0, Target: "127.0.0.1", Port: 443, Confirmed: true}); err == nil {
		t.Fatal("loopback VPN server accepted")
	}
	if _, err := resolvePublicIPv4("192.168.1.1"); err == nil {
		t.Fatal("private target accepted")
	}
	_ = r.Stop()
}
