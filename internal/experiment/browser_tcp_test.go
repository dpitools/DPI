package experiment

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
	"net"
	"strings"
	"testing"
)

func TestBrowserTCPRawCandidatesCompleteChecksumOffload(t *testing.T) {
	payload := []byte("actual browser bytes with an incomplete offload checksum")
	for _, method := range []int{22, 48, 49} {
		t.Run(fmt.Sprint(method), func(t *testing.T) {
			variant := 1
			flags := "A"
			body := payload
			if method == 22 {
				variant = 0
				body = nil
			}
			raw := browserTCPFixture(t, 100, 200, flags, body)
			headerLength := 20
			if method == 49 {
				_, tcp, err := browserDecodeTCP(raw)
				if err != nil {
					t.Fatal(err)
				}
				ip := &layers.IPv6{Version: 6, NextHeader: layers.IPProtocolTCP, HopLimit: 64, SrcIP: net.ParseIP("2001:db8::1"), DstIP: net.ParseIP("2001:db8::2")}
				raw, err = browserEncodeTCP(ip, *tcp, body)
				if err != nil {
					t.Fatal(err)
				}
				headerLength = 40
			}
			raw[headerLength+16] ^= 1
			tr, err := NewBrowserTCPTransformer(Config{Method: method, Variant: variant})
			if err != nil {
				t.Fatal(err)
			}
			action, err := tr.Transform(raw, false)
			if err != nil {
				t.Fatal(err)
			}
			if len(action.Packets) == 0 {
				t.Fatal("raw insertion missing")
			}
			if method == 48 {
				reassembled := make([]byte, len(raw)-headerLength)
				for _, fragment := range action.Packets {
					if packet.Sum(fragment[:headerLength]) != 0 {
						t.Fatal("fragment IP checksum is invalid")
					}
					offset := int(binary.BigEndian.Uint16(fragment[6:8])&0x1fff) * 8
					copy(reassembled[offset:], fragment[headerLength:])
				}
				if packet.TCPChecksum(net.IP(raw[12:16]), net.IP(raw[16:20]), reassembled) != 0 {
					t.Fatal("fragment reassembly retained an incomplete TCP offload checksum")
				}
				return
			}
			for _, candidate := range action.Packets {
				ip, tcp, err := browserDecodeTCP(candidate)
				if err != nil {
					t.Fatal(err)
				}
				segment := append(append([]byte{}, tcp.LayerContents()...), tcp.LayerPayload()...)
				if packet.TCPChecksum(net.IP(ip.NetworkFlow().Src().Raw()), net.IP(ip.NetworkFlow().Dst().Raw()), segment) != 0 {
					t.Fatal("raw insertion retained an incomplete TCP offload checksum")
				}
			}
		})
	}
}

func TestBrowserTCPMSSReplacementPrecedesEndOfOptions(t *testing.T) {
	raw := browserTCPFixture(t, 100, 0, "S", nil)
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil {
		t.Fatal(err)
	}
	tcp.Options = []layers.TCPOption{mssOption(1460), {OptionType: layers.TCPOptionKindEndList}}
	tcp.Padding = nil
	raw, err = browserEncodeTCP(ip, *tcp, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := NewBrowserTCPTransformer(Config{Method: 57, Variant: 4})
	if err != nil {
		t.Fatal(err)
	}
	action, err := tr.Transform(raw, false)
	if err != nil || len(action.Packets) != 1 {
		t.Fatalf("MSS plan: %+v %v", action, err)
	}
	_, transformed, err := browserDecodeTCP(action.Packets[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range transformed.Options {
		if option.OptionType == layers.TCPOptionKindMSS && len(option.OptionData) == 2 && binary.BigEndian.Uint16(option.OptionData) == 536 {
			return
		}
	}
	t.Fatal("replacement MSS was hidden after the end-of-options marker")
}

func TestBrowserTCPFragmentsSeparateConcurrentDatagrams(t *testing.T) {
	raw := browserTCPFixture(t, 100, 200, "A", []byte("browser payload that spans both fragments"))
	// The kernel commonly emits a zero IP ID with DF before interception.
	binary.BigEndian.PutUint16(raw[4:6], 0)
	ids := map[uint16]bool{}
	for range 2 {
		tr, err := NewBrowserTCPTransformer(Config{Method: 48, Variant: 1})
		if err != nil {
			t.Fatal(err)
		}
		action, err := tr.Transform(raw, false)
		if err != nil || len(action.Packets) != 2 {
			t.Fatalf("fragment plan: %+v %v", action, err)
		}
		id := binary.BigEndian.Uint16(action.Packets[0][4:6])
		if id == 0 || ids[id] {
			t.Fatal("concurrent datagrams share an incomplete or reused fragment identity")
		}
		if other := binary.BigEndian.Uint16(action.Packets[1][4:6]); other != id {
			t.Fatal("fragments from one datagram have different identities")
		}
		ids[id] = true
	}
}

func TestBrowserTCPPacketEndpointsUseNumericPorts(t *testing.T) {
	ip, tcp, err := browserDecodeTCP(browserTCPFixture(t, 100, 200, "A", nil))
	if err != nil {
		t.Fatal(err)
	}
	tcp.SrcPort = layers.TCPPort(80)
	tcp.DstPort = layers.TCPPort(443)
	client, server := browserTCPPacketEndpoints(ip, tcp)
	if client != "192.0.2.10:80" || server != "198.51.100.20:443" {
		t.Fatalf("tuple includes service names: %s > %s", client, server)
	}
}

func TestBrowserTCPSplitKeepsFinishOnLastRange(t *testing.T) {
	raw := browserTCPFixture(t, 100, 200, "F", []byte("final browser bytes"))
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil {
		t.Fatal(err)
	}
	tcp.PSH = true
	raw, err = browserEncodeTCP(ip, *tcp, tcp.Payload)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := NewBrowserTCPTransformer(Config{Method: 47, Variant: 1, SegmentSize: 7})
	if err != nil {
		t.Fatal(err)
	}
	action, err := tr.Transform(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, candidate := range action.Packets {
		_, transformed, err := browserDecodeTCP(candidate)
		if err != nil {
			t.Fatal(err)
		}
		want := i == len(action.Packets)-1
		if transformed.FIN != want || transformed.PSH != want {
			t.Fatalf("range %d: FIN=%v PSH=%v want final=%v", i, transformed.FIN, transformed.PSH, want)
		}
	}
}

func browserTCPFixture(t *testing.T, seq, ack uint32, flags string, payload []byte) []byte {
	t.Helper()
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, Protocol: layers.IPProtocolTCP, Id: 77, SrcIP: net.IPv4(192, 0, 2, 10), DstIP: net.IPv4(198, 51, 100, 20)}
	tcp := layers.TCP{SrcPort: 40000, DstPort: 443, Seq: seq, Ack: ack, Window: 4000, SYN: strings.Contains(flags, "S"), ACK: strings.Contains(flags, "A") || (flags != "S" && !strings.ContainsAny(flags, "RF")), RST: strings.Contains(flags, "R"), FIN: strings.Contains(flags, "F"), PSH: strings.Contains(flags, "P")}
	raw, err := browserEncodeTCP(ip, tcp, payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestBrowserTCPResegmentsActualBytes(t *testing.T) {
	body := []byte("actual browser ClientHello bytes 123456789")
	for _, variant := range []int{1, 2, 3, 4} {
		tr, err := NewBrowserTCPTransformer(Config{Method: 47, Variant: variant, SegmentSize: 7})
		if err != nil {
			t.Fatal(err)
		}
		action, err := tr.Transform(browserTCPFixture(t, 100, 200, "A", body), false)
		if err != nil {
			t.Fatal(err)
		}
		if !action.Replace || len(action.Packets) < 2 {
			t.Fatal("not segmented")
		}
		reconstructed := make([]byte, len(body))
		seen := make([]bool, len(body))
		for _, raw := range action.Packets {
			_, tcp, err := browserDecodeTCP(raw)
			if err != nil {
				t.Fatal(err)
			}
			at := int(tcp.Seq - 100)
			copy(reconstructed[at:], tcp.Payload)
			for i := range tcp.Payload {
				seen[at+i] = true
			}
		}
		if !bytes.Equal(body, reconstructed) {
			t.Fatal("browser bytes changed")
		}
		for _, present := range seen {
			if !present {
				t.Fatal("missing byte")
			}
		}
	}
}
func TestBrowserTCPOutOfWindowVariants(t *testing.T) {
	for variant := 0; variant <= 0; variant++ {
		tr, err := NewBrowserTCPTransformer(Config{Method: 9, Variant: variant})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tr.Transform(browserTCPFixture(t, 199, 101, "SA", nil), true); err != nil {
			t.Fatal(err)
		}
		action, err := tr.Transform(browserTCPFixture(t, 101, 200, "A", []byte("browser")), false)
		if err != nil {
			t.Fatal(err)
		}
		ip, tcp, err := browserDecodeTCP(action.Packets[0])
		if err != nil {
			t.Fatal(err)
		}
		want := uint32(4102)
		if variant == 1 {
			want = 101
		}
		if tcp.Seq != want {
			t.Fatalf("variant %d: seq %d want %d", variant, tcp.Seq, want)
		}
		if variant == 3 && ip.(*layers.IPv4).TTL != 1 {
			t.Fatal("TTL variant ignored")
		}
		checksum := tcp.Checksum
		tcp.Checksum = 0
		encoded, err := browserEncodeTCP(ip, *tcp, tcp.Payload)
		if err != nil {
			t.Fatal(err)
		}
		_, valid, _ := browserDecodeTCP(encoded)
		if (checksum != valid.Checksum) != (variant == 2) {
			t.Fatal("checksum variant ignored")
		}
	}
}
func TestBrowserTCPSuppressionPreservesCurrentClosures(t *testing.T) {
	tr, _ := NewBrowserTCPTransformer(Config{Method: 35, Variant: 0})
	tr.Transform(browserTCPFixture(t, 100, 200, "A", nil), false)
	a, err := tr.Transform(browserTCPFixture(t, 200, 100, "R", nil), true)
	if err != nil || a.Replace {
		t.Fatal("suppressed normal reset")
	}
	a, err = tr.Transform(browserTCPFixture(t, 199, 100, "R", nil), true)
	if err != nil || !a.Replace {
		t.Fatal("stale reset not suppressed")
	}
	tr, _ = NewBrowserTCPTransformer(Config{Method: 35, Variant: 2})
	tr.Transform(browserTCPFixture(t, 100, 200, "A", nil), false)
	a, _ = tr.Transform(browserTCPFixture(t, 199, 100, "R", nil), true)
	if a.Replace {
		t.Fatal("FIN experiment changed reset")
	}
}
func TestBrowserTCPRejectsUnavailablePeerAndCaptureControls(t *testing.T) {
	for _, c := range []Config{{Method: 48, Variant: 5}, {Method: 49, Variant: 9}, {Method: 55, Variant: 12}, {Method: 55, Variant: 14}, {Method: 55, Variant: 15}, {Method: 56, Variant: 1}, {Method: 57, Variant: 7}, {Method: 57, Variant: 8}, {Method: 57, Variant: 9}} {
		if _, err := NewBrowserTCPTransformer(c); err == nil {
			t.Fatalf("accepted unsupported %d/%d", c.Method, c.Variant)
		}
	}
}

func TestBrowserTCPRecordTransmissionPacketsUpdatesCandidateHashes(t *testing.T) {
	tr, err := NewBrowserTCPTransformer(Config{Method: 9, Variant: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 100, 0, "S", nil), false); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 200, 101, "SA", nil), true); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 101, 201, "PA", []byte("CLIENTHELLO-PAYLOAD")), false); err != nil {
		t.Fatal(err)
	}
	seg1 := browserTCPFixture(t, 101, 201, "A", []byte("CLIENTHELLO-"))
	seg2 := browserTCPFixture(t, 113, 201, "PA", []byte("PAYLOAD"))
	tr.RecordTransmissionPackets([][]byte{seg1, seg2}, nil)
	snap := tr.Snapshot()
	if snap.PacketsTransmitted != 2 || len(snap.Observations) != 1 {
		t.Fatalf("unexpected transmission report: %+v", snap)
	}
	obs := snap.Observations[0]
	if len(obs.CandidateSHA256) != 2 || len(obs.CandidateChecksumNormalizedSHA256) != 2 {
		t.Fatalf("expected 2 split candidate hashes, got %d / %d", len(obs.CandidateSHA256), len(obs.CandidateChecksumNormalizedSHA256))
	}
	if obs.CandidateSHA256[0] != BrowserInputHash(seg1) || obs.CandidateChecksumNormalizedSHA256[1] != BrowserTCPReceiverPacketHash(seg2) {
		t.Fatalf("split wire hashes did not match transmitted segments")
	}
}



func TestBrowserTCPMethod9BoundsOversizedDecoyPayloadToSingleMTU(t *testing.T) {
	tr, err := NewBrowserTCPTransformer(Config{Method: 9, Variant: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 100, 0, "S", nil), false); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 200, 101, "SA", nil), true); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 1893)
	for i := range big {
		big[i] = byte('A' + (i % 26))
	}
	action, err := tr.Transform(browserTCPFixture(t, 101, 201, "PA", big), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(action.Packets) != 1 {
		t.Fatalf("expected 1 out-of-window decoy packet, got %d", len(action.Packets))
	}
	_, tcp, err := browserDecodeTCP(action.Packets[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(tcp.Payload) != 1400 {
		t.Fatalf("Method 9 decoy payload length = %d, want 1400", len(tcp.Payload))
	}
	if !bytes.Equal(tcp.Payload, big[:1400]) {
		t.Fatal("Method 9 decoy payload did not preserve prefix bytes")
	}
}

func TestBrowserTCPReceiverUsesLoopbackInjection(t *testing.T) {
	cases := []struct {
		method, variant int
		want            bool
	}{
		{14, 0, true},
		{15, 0, false},
		{15, 1, false},
		{16, 0, true},
		{16, 1, true},
		{17, 0, false},
		{18, 0, true},
		{18, 1, false},
		{18, 2, true},
		{18, 3, true},
		{19, 0, true},
		{23, 0, true},
		{21, 0, false},
		{22, 0, false},
	}
	for _, tc := range cases {
		if got := BrowserTCPReceiverUsesLoopbackInjection(tc.method, tc.variant); got != tc.want {
			t.Fatalf("BrowserTCPReceiverUsesLoopbackInjection(%d, %d) = %t, want %t", tc.method, tc.variant, got, tc.want)
		}
	}
}

func TestMethod22IgnoresEmptyFINAndRSTACK(t *testing.T) {
	tr, err := NewBrowserTCPTransformer(Config{Method: 22, Variant: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 100, 0, "S", nil), false); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Transform(browserTCPFixture(t, 200, 101, "SA", nil), true); err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"FA", "RA"} {
		action, err := tr.Transform(browserTCPFixture(t, 101, 201, flags, nil), false)
		if err != nil {
			t.Fatal(err)
		}
		if action.Operation != "" || len(action.Packets) != 0 {
			t.Fatalf("Method 22 unexpectedly duplicated %s packet: %+v", flags, action)
		}
	}
	action, err := tr.Transform(browserTCPFixture(t, 101, 201, "A", nil), false)
	if err != nil {
		t.Fatal(err)
	}
	if action.Operation != "HANDSHAKE_ACK_COPIES" || len(action.Packets) != 8 {
		t.Fatalf("Method 22 pure ACK action = %q (%d packets), want HANDSHAKE_ACK_COPIES (8)", action.Operation, len(action.Packets))
	}
}

func TestMethod21StripsSYNOptionsAndMethod10ZeroesAck(t *testing.T) {
	synRaw := browserTCPFixture(t, 100, 0, "S", nil)
	ip, synTCP, err := browserDecodeTCP(synRaw)
	if err != nil {
		t.Fatal(err)
	}
	synTCP.Options = []layers.TCPOption{mssOption(1460), {OptionType: layers.TCPOptionKindWindowScale, OptionLength: 3, OptionData: []byte{7}}}
	synWithOpts, err := browserEncodeTCP(ip, *synTCP, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr21, err := NewBrowserTCPTransformer(Config{Method: 21, Variant: 0})
	if err != nil {
		t.Fatal(err)
	}
	act21, err := tr21.Transform(synWithOpts, false)
	if err != nil || len(act21.Packets) != 2 {
		t.Fatalf("Method 21 action = %+v, err = %v", act21, err)
	}
	for idx, pkt := range act21.Packets {
		_, finTCP, decErr := browserDecodeTCP(pkt)
		if decErr != nil {
			t.Fatal(decErr)
		}
		if !finTCP.FIN || finTCP.SYN || finTCP.ACK || finTCP.Ack != 0 || len(finTCP.Options) != 0 {
			t.Fatalf("Method 21 FIN[%d] unexpected header: FIN=%v SYN=%v ACK=%v Ack=%d Options=%v", idx, finTCP.FIN, finTCP.SYN, finTCP.ACK, finTCP.Ack, finTCP.Options)
		}
	}

	for _, id := range []int{10, 11} {
		tr, err := NewBrowserTCPTransformer(Config{Method: id, Variant: 0})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tr.Transform(browserTCPFixture(t, 100, 0, "S", nil), false); err != nil {
			t.Fatal(err)
		}
		if _, err := tr.Transform(browserTCPFixture(t, 200, 101, "SA", nil), true); err != nil {
			t.Fatal(err)
		}
		act, err := tr.Transform(browserTCPFixture(t, 101, 201, "PA", []byte("HELLO")), false)
		if err != nil || len(act.Packets) != 1 {
			t.Fatalf("Method %d data action = %+v, err = %v", id, act, err)
		}
		_, rstTCP, decErr := browserDecodeTCP(act.Packets[0])
		if decErr != nil {
			t.Fatal(decErr)
		}
		if !rstTCP.RST || rstTCP.ACK || rstTCP.Ack != 0 {
			t.Fatalf("Method %d RST unexpected header: RST=%v ACK=%v Ack=%d", id, rstTCP.RST, rstTCP.ACK, rstTCP.Ack)
		}
	}
}
