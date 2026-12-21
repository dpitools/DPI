package experiment

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"testing"

	"github.com/google/gopacket/layers"
	"medodpi/internal/packet"
)

func receiverFixture(t *testing.T, ipv6 bool, seq, ack uint32, flags string, options []layers.TCPOption) []byte {
	t.Helper()
	raw := browserTCPFixture(t, seq, ack, flags, nil)
	ip, tcp, err := browserDecodeTCP(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ipv6 {
		ip = &layers.IPv6{Version: 6, NextHeader: layers.IPProtocolTCP, HopLimit: 64, SrcIP: net.ParseIP("2001:db8::1"), DstIP: net.ParseIP("2001:db8::2")}
	}
	tcp.Options, tcp.Padding = options, nil
	raw, err = browserEncodeTCP(ip, *tcp, nil)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestBrowserTCPReceiverPlans(t *testing.T) {
	options := []layers.TCPOption{mssOption(1440), {OptionType: layers.TCPOptionKindSACKPermitted, OptionLength: 2}, {OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: []byte{0, 0, 1, 7, 0, 0, 0, 9}}, {OptionType: layers.TCPOptionKindNop}, {OptionType: layers.TCPOptionKindWindowScale, OptionLength: 3, OptionData: []byte{7}}}
	for _, ipv6 := range []bool{false, true} {
		for _, method := range []int{14, 15, 16, 17, 18, 19, 23} {
			m, _ := MethodByID(method)
			for variant := range m.Variants {
				t.Run(fmt.Sprintf("ipv6=%t/%d/%d", ipv6, method, variant), func(t *testing.T) {
					tr, err := NewBrowserTCPTransformer(Config{Method: method, Variant: variant})
					if err != nil {
						t.Fatal(err)
					}
					if _, err = tr.Transform(receiverFixture(t, ipv6, 100, 0, "S", options), false); err != nil {
						t.Fatal(err)
					}
					original := receiverFixture(t, ipv6, 900, 101, "SA", options)
					action, err := tr.Transform(original, true)
					if err != nil || action.Operation == "" {
						t.Fatalf("receiver plan: %+v %v", action, err)
					}
					want := map[int]int{14: 2, 15: 1, 16: 2, 17: 1, 18: 3, 19: 2, 23: 10}[method]
					if method == 18 && variant != 0 {
						want = variant
					}
					if method == 15 && variant == 1 {
						want = 0
					}
					if len(action.Packets) != want || action.Replace != (want > 0) {
						t.Fatalf("wrong delivery plan: %+v want %d", action, want)
					}
					for index, raw := range action.Packets {
						ip, tcp, err := browserDecodeTCP(raw)
						if err != nil {
							t.Fatal(err)
						}
						if tcp.Seq != 900 || tcp.SrcPort == 0 || tcp.DstPort == 0 {
							t.Fatal("receiver tuple/sequence was not preserved")
						}
						segment := append(append([]byte(nil), tcp.Contents...), tcp.Payload...)
						if packet.TCPChecksum(net.IP(ip.NetworkFlow().Src().Raw()), net.IP(ip.NetworkFlow().Dst().Raw()), segment) != 0 {
							t.Fatal("invalid receiver candidate checksum")
						}
						switch method {
						case 14:
							if !tcp.SYN || tcp.ACK || tcp.Ack != 0 || !bytes.Equal(tcp.Payload, [][]byte{nil, []byte("X")}[index]) {
								t.Fatal("receiver SYN sequence differs")
							}
						case 15:
							if tcp.Ack != 100101 || !tcp.SYN || !tcp.ACK {
								t.Fatal("bad acknowledgement missing")
							}
							if variant >= 2 {
								found := false
								for _, option := range tcp.Options {
									if option.OptionType == layers.TCPOptionKindTimestamps {
										found = len(option.OptionData) >= 8 && bytes.Equal(option.OptionData[:8], options[2].OptionData)
									}
								}
								if !found {
									t.Fatal("negotiated timestamp values were invented or lost")
								}
							}
						case 16:
							bad := index == 0 && variant == 0 || index == 1 && variant == 1
							if bad && (tcp.Ack != 100101 || len(tcp.Payload) != 0) || !bad && (tcp.Ack != 101 || string(tcp.Payload) != "X") {
								t.Fatal("receiver packet ordering differs")
							}
						case 17:
							if tcp.Window != 10 || tcp.Ack != 101 {
								t.Fatal("receive window was not changed to ten")
							}
							mss, timestamp, sack := false, false, false
							for _, option := range tcp.Options {
								if option.OptionType == layers.TCPOptionKindWindowScale {
									t.Fatal("window scale was retained")
								}
								mss = mss || option.OptionType == layers.TCPOptionKindMSS && binary.BigEndian.Uint16(option.OptionData) == 1440
								timestamp = timestamp || option.OptionType == layers.TCPOptionKindTimestamps && bytes.Equal(option.OptionData, options[2].OptionData)
								sack = sack || option.OptionType == layers.TCPOptionKindSACKPermitted
							}
							if !mss || !timestamp || !sack {
								t.Fatal("unrelated server options lost")
							}
						case 18:
							if string(tcp.Payload) != "LAB" || !tcp.SYN || !tcp.ACK {
								t.Fatal("payload SYN/ACK missing")
							}
						case 19:
							if index == 0 && (tcp.SYN || tcp.ACK || tcp.RST || tcp.FIN || tcp.PSH || tcp.URG || tcp.ECE || tcp.CWR || tcp.NS) || index == 1 && (!tcp.SYN || !tcp.ACK) {
								t.Fatal("null-flag control missing")
							}
						case 23:
							if index < 9 && tcp.Ack != 100101 || index == 9 && tcp.Ack != 101 {
								t.Fatal("nine bad ACKs and final genuine ACK missing")
							}
						}
					}
					again, err := tr.Transform(original, true)
					if err != nil || again.Replace || again.Operation != "" || len(again.Packets) != 0 {
						t.Fatal("receiver experiment repeated on retransmission")
					}
					tr.RecordInboundDelivery(max(0, want-1), min(1, want), true, nil)
					report := tr.Snapshot()
					if report.PacketsTransmitted != 0 || report.InboundVerdictsApplied != 1 || len(report.Observations) != 1 || report.Observations[0].Direction != "inbound" {
						t.Fatal("local receiver delivery mislabeled as outbound transmission")
					}
				})
			}
		}
	}
}

func TestBrowserTCPReceiverRequiresMatchingGenuineHandshake(t *testing.T) {
	tr, _ := NewBrowserTCPTransformer(Config{Method: 17})
	reply := receiverFixture(t, false, 900, 101, "SA", nil)
	if a, _ := tr.Transform(reply, true); a.Operation != "" {
		t.Fatal("unobserved client handshake accepted")
	}
	tr.Transform(receiverFixture(t, false, 100, 0, "S", nil), false)
	for _, flags := range []string{"A", "R", "S"} {
		if a, _ := tr.Transform(receiverFixture(t, false, 900, 101, flags, nil), true); a.Operation != "" {
			t.Fatal("non SYN/ACK changed")
		}
	}
	if a, _ := tr.Transform(receiverFixture(t, false, 900, 102, "SA", nil), true); a.Operation != "" {
		t.Fatal("unrelated acknowledgement changed")
	}
	if a, err := tr.Transform(reply, true); err != nil || a.Operation == "" {
		t.Fatal("valid server reply rejected", err)
	}
	tr, _ = NewBrowserTCPTransformer(Config{Method: 15, Variant: 2})
	tr.Transform(receiverFixture(t, false, 100, 0, "S", nil), false)
	if _, err := tr.Transform(reply, true); err == nil {
		t.Fatal("invented absent negotiated timestamps")
	}
}

func TestBrowserTCPReceiverCaptureHashOnlyNormalizesChecksumCompletion(t *testing.T) {
	for _, ipv6 := range []bool{false, true} {
		raw := receiverFixture(t, ipv6, 900, 101, "SA", nil)
		hash := BrowserTCPReceiverPacketHash(raw)
		if hash == "" {
			t.Fatal("valid receiver packet rejected")
		}
		header := 20
		if ipv6 {
			header = 40
		}
		seed := append([]byte(nil), raw...)
		seed[header+16] ^= 0x80
		if hash != BrowserTCPReceiverPacketHash(seed) {
			t.Fatal("capture offload seed not normalized")
		}
		for _, offset := range []int{header, header + 4, header + 8, header + 13, header + 14} {
			changed := append([]byte(nil), raw...)
			changed[offset] ^= 1
			if hash == BrowserTCPReceiverPacketHash(changed) {
				t.Fatal("tuple/sequence/flags/window change accepted as checksum completion", offset)
			}
		}
	}
}
