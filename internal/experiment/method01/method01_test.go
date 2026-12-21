package method01

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

func TestRFCWindowCases(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		seq, length, next, window uint32
		syn, fin                  bool
		want                      string
		accept                    bool
	}{
		{"normal", 100, 10, 100, 50, false, false, "INSIDE_WINDOW", true},
		{"below", 80, 10, 100, 50, false, false, "OUTSIDE_WINDOW", false},
		{"beyond", 150, 10, 100, 50, false, false, "OUTSIDE_WINDOW", false},
		{"overlap-left", 95, 10, 100, 50, false, false, "OVERLAPPING_WINDOW", true},
		{"overlap-right", 145, 10, 100, 50, false, false, "OVERLAPPING_WINDOW", true},
		{"zero-empty", 100, 0, 100, 0, false, false, "ZERO_WINDOW", true},
		{"zero-data", 100, 1, 100, 0, false, false, "ZERO_WINDOW", false},
		{"wrap", 2, 4, 0xfffffffc, 12, false, false, "INSIDE_WINDOW", true},
		{"syn-consumes", 149, 0, 100, 50, true, false, "INSIDE_WINDOW", true},
		{"fin-consumes", 150, 0, 100, 50, false, true, "OUTSIDE_WINDOW", false},
		{"spans-entire-window-RFC-endpoints", 90, 80, 100, 50, false, false, "OUTSIDE_WINDOW", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Classify(Segment{Sequence: tc.seq, PayloadLength: tc.length, SYN: tc.syn, FIN: tc.fin}, &Window{Next: tc.next, Size: tc.window})
			if a.Classification != tc.want || a.Acceptable == nil || *a.Acceptable != tc.accept {
				t.Fatalf("%+v", a)
			}
		})
	}
	if a := Classify(Segment{}, nil); a.Classification != "INSUFFICIENT_STATE" || a.Acceptable != nil {
		t.Fatal(a)
	}
	if a := Classify(Segment{Sequence: 1 << 31}, &Window{Next: 0, Size: 10}); a.Classification != "AMBIGUOUS" {
		t.Fatal(a)
	}
}
func ptr[T any](v T) *T { return &v }
func fixtureState() *flow.Flow {
	return &flow.Flow{Client: "[192.0.2.1]:41000", Server: "[192.0.2.2]:8080", State: "ESTABLISHED", Handshake: true, WindowNegotiated: true, Directions: [2]flow.Direction{{Initial: ptr(uint32(1000)), Next: ptr(uint32(1001)), Window: 100, Scale: ptr(uint8(2))}, {Initial: ptr(uint32(5000)), Next: ptr(uint32(5001)), Ack: 1001, Window: 200, Scale: ptr(uint8(3)), EffectiveWindow: ptr(uint32(200))}}}
}
func TestProbeDerivedFromPeerACKAndLength(t *testing.T) {
	s := fixtureState()
	payload := []byte("CONTROL")
	raw, a, e := BuildProbe(s, "192.0.2.1:41000", "192.0.2.2:8080", payload, 1500)
	if e != nil {
		t.Fatal(e)
	}
	if a.Sequence != 1001-uint32(len(payload)) || a.Length != uint32(len(payload)) || a.Window.Size != 200 || a.Classification != "OUTSIDE_WINDOW" {
		t.Fatalf("%+v", a)
	}
	payload[0] = 'X'
	if e = ValidatePacket(raw, []byte("CONTROL")); e != nil {
		t.Fatal("payload aliases input", e)
	}
	raw[len(raw)-1] ^= 1
	if e = ValidatePacket(raw, []byte("CONTROL")); e == nil {
		t.Fatal("invalid checksum accepted")
	}
	s.Directions[0].Next = ptr(uint32(1010))
	if _, _, e = BuildProbe(s, "192.0.2.1:41000", "192.0.2.2:8080", []byte("x"), 1500); e == nil {
		t.Fatal("stale/data-bearing connection accepted")
	}
}
func makePacket(t *testing.T, src, dst string, seq, ack uint32, flags string, scale *uint8, payload string, number uint64) *packet.Packet {
	t.Helper()
	opts := []layers.TCPOption{}
	if scale != nil {
		opts = append(opts, layers.TCPOption{OptionType: layers.TCPOptionKindWindowScale, OptionLength: 3, OptionData: []byte{*scale}})
	}
	raw, e := serialize(net.ParseIP(src), net.ParseIP(dst), 41000, 8080, seq, ack, 100, flags, opts, []byte(payload))
	if e != nil {
		t.Fatal(e)
	}
	// Reverse both ports for peer traffic.
	if src == "192.0.2.2" || src == "2001:db8::2" {
		raw, e = serialize(net.ParseIP(src), net.ParseIP(dst), 8080, 41000, seq, ack, 100, flags, opts, []byte(payload))
		if e != nil {
			t.Fatal(e)
		}
	}
	return packet.Decode(raw, gopacket.CaptureInfo{Timestamp: time.Unix(100, int64(number)*1000), CaptureLength: len(raw), Length: len(raw)}, layers.LinkTypeRaw, number)
}
func TestHandshakeScaleRetransmissionOutOfOrderAndIPv6(t *testing.T) {
	for _, ips := range [][2]string{{"192.0.2.1", "192.0.2.2"}, {"2001:db8::1", "2001:db8::2"}} {
		a := NewAnalyzer()
		a.Add(makePacket(t, ips[0], ips[1], 1000, 0, "S", ptr(uint8(2)), "", 1))
		a.Add(makePacket(t, ips[1], ips[0], 5000, 1001, "SA", ptr(uint8(3)), "", 2))
		ack := a.Add(makePacket(t, ips[0], ips[1], 1001, 5001, "A", nil, "", 3))
		if ack.Analysis.Window == nil || ack.Analysis.Window.Size != 100 {
			t.Fatalf("SYN window scaled: %+v", ack)
		}
		a.Add(makePacket(t, ips[1], ips[0], 5001, 1001, "A", nil, "", 4))
		row := a.Add(makePacket(t, ips[0], ips[1], 1001, 5001, "PA", nil, "abc", 5))
		if row.Analysis.Window.Size != 800 || row.Analysis.Classification != "INSIDE_WINDOW" {
			t.Fatalf("scale negotiation: %+v", row)
		}
		duplicate := makePacket(t, ips[0], ips[1], 1001, 5001, "PA", nil, "abc", 6)
		a.Add(duplicate)
		if !strings.Contains(strings.Join(duplicate.Analysis, " "), "retransmission") {
			t.Fatal("no retransmission annotation")
		}
		gap := makePacket(t, ips[0], ips[1], 1010, 5001, "PA", nil, "abc", 7)
		a.Add(gap)
		if !strings.Contains(strings.Join(gap.Analysis, " "), "out-of-order") {
			t.Fatal("no gap annotation")
		}
		bad := makePacket(t, ips[0], ips[1], 1001, 5001, "PA", nil, "abc", 8)
		bad.Checksum = "invalid or TX offload artifact"
		if row = a.Add(bad); row.Analysis.Classification != "AMBIGUOUS" {
			t.Fatal(row)
		}
		truncated := makePacket(t, ips[0], ips[1], 1001, 5001, "PA", nil, "abc", 9)
		truncated.Truncated = true
		if row = a.Add(truncated); row.Analysis.Classification != "AMBIGUOUS" {
			t.Fatal(row)
		}
		missing := NewAnalyzer().Add(makePacket(t, ips[0], ips[1], 1001, 5001, "PA", nil, "abc", 10))
		if missing.Analysis.Classification != "INSUFFICIENT_STATE" {
			t.Fatal(missing)
		}
	}
}
func TestSimulationsAndStreamingFixtures(t *testing.T) {
	for _, v6 := range []bool{false, true} {
		for _, scenario := range []string{"A", "B", "C"} {
			r, e := Simulate(scenario, 1000, 5000, Window{Next: 1000, Size: 200}, []byte("hello"), v6)
			if e != nil {
				t.Fatal(e)
			}
			want := 1
			if scenario == "C" {
				want = 2
			}
			if len(r.Frames) != want {
				t.Fatal(r)
			}
			var b bytes.Buffer
			w := pcapgo.NewWriter(&b)
			if e = w.WriteFileHeader(65535, layers.LinkTypeRaw); e != nil {
				t.Fatal(e)
			}
			for i, raw := range r.Frames {
				if e = ValidatePacket(raw, []byte("hello")); e != nil {
					t.Fatal(e)
				}
				if e = w.WritePacket(gopacket.CaptureInfo{Timestamp: time.Unix(0, int64(i)*1000), CaptureLength: len(raw), Length: len(raw)}, raw); e != nil {
					t.Fatal(e)
				}
			}
			report, e := Analyze(context.Background(), bytes.NewReader(b.Bytes()), 1)
			if e != nil {
				t.Fatal(e)
			}
			if report.TCPPackets != uint64(want) || len(report.Rows) != 1 || report.RowsTruncated != (want > 1) {
				t.Fatal(report)
			}
			// Keep a tiny reusable synthetic fixture in each test's output directory.
			if e = os.WriteFile(filepath.Join(t.TempDir(), "fixture.pcap"), b.Bytes(), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func TestAllowlistActivationAndMode(t *testing.T) {
	settings := Settings{Enabled: true, Targets: []Target{{Name: "owned", IP: "192.0.2.2", Port: 8080, Interfaces: []string{"eth0", "wg0"}, PhysicalInterface: "eth0", Modes: []string{"DIRECT", "VPN"}, VPNPeerIP: "198.51.100.2", VPNPeerPort: 51820, VPNTransport: "udp"}}}
	r := LiveRequest{TargetName: "owned", Profile: "B", Interface: "eth0", Mode: "DIRECT", Payload: "control", Activated: true}
	if _, e := settings.Resolve(r); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*LiveRequest){func(r *LiveRequest) { r.Activated = false }, func(r *LiveRequest) { r.TargetName = "other" }, func(r *LiveRequest) { r.Interface = "other" }, func(r *LiveRequest) { r.Profile = "other" }, func(r *LiveRequest) { r.Mode = "VPN" }, func(r *LiveRequest) { r.Payload = strings.Repeat("x", 513) }} {
		bad := r
		change(&bad)
		if _, e := settings.Resolve(bad); e == nil {
			t.Fatalf("bad request accepted %+v", bad)
		}
	}
	r.Mode = "VPN"
	r.Interface = "wg0"
	if _, e := settings.Resolve(r); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	b, _ := json.Marshal(settings)
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := LoadSettings(path); e != nil {
		t.Fatal(e)
	}
}
func TestCaptureComparisonAndExports(t *testing.T) {
	c := CaptureReport{Rows: []Row{{FlowID: "c", Sequence: 1, Timestamp: time.Unix(0, 0)}, {FlowID: "c", Sequence: 2, Timestamp: time.Unix(1, 0)}}}
	s := CaptureReport{Rows: []Row{{FlowID: "s", Sequence: 2, Timestamp: time.Unix(1, 5000000)}, {FlowID: "s", Sequence: 1, Timestamp: time.Unix(0, 5000000)}}}
	r, e := Compare(c, s, "c", "s", "INTERNATIONAL", nil)
	if e != nil || r.Matched != 2 || r.Reordered != 1 || r.OffsetMS != 5 {
		t.Fatal(r, e)
	}
	for _, format := range []string{"json", "csv", "html"} {
		var b bytes.Buffer
		if e = Export(&b, format, map[string]string{"Evidence": "<script>"}); e != nil || b.Len() == 0 {
			t.Fatal(e)
		}
		if format == "html" && strings.Contains(b.String(), "<script>") {
			t.Fatal("HTML export injection")
		}
	}
}
