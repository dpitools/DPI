package experiment

import (
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"net"
	"strings"
	"time"
)

func Encode(specs []Spec) ([]Fixture, error) {
	out := []Fixture{}
	for i, s := range specs {
		if len(s.Payload) > 65495 {
			return nil, fmt.Errorf("payload exceeds IPv4 TCP length")
		}
		optionBytes := 0
		for _, option := range s.Options {
			if option.OptionType == layers.TCPOptionKindEndList || option.OptionType == layers.TCPOptionKindNop {
				optionBytes++
			} else {
				// FixLengths serializes from OptionData, regardless of the caller's
				// OptionLength. Bound the bytes which will actually enter the header.
				optionBytes += 2 + len(option.OptionData)
			}
		}
		if optionBytes > 40 {
			return nil, fmt.Errorf("TCP options exceed 40 bytes")
		}
		ipOptionBytes := 0
		for _, option := range s.IPOptions {
			if option.OptionType == 0 || option.OptionType == 1 {
				ipOptionBytes++
			} else {
				if option.OptionLength < 2 || len(option.OptionData) > int(option.OptionLength)-2 {
					return nil, fmt.Errorf("invalid IPv4 option length")
				}
				ipOptionBytes += int(option.OptionLength)
			}
		}
		if ipOptionBytes > 40 {
			return nil, fmt.Errorf("IPv4 options exceed 40 bytes")
		}
		if s.IPv6 && (len(s.IPOptions) > 0 || s.BadIPChecksum) {
			return nil, fmt.Errorf("IPv4 options and header checksum do not apply to IPv6")
		}
		src, dst := net.IPv4(10, 10, 1, 2), net.IPv4(10, 10, 2, 2)
		sport, dport := uint16(40000), uint16(8080)
		sm, dm := net.HardwareAddr{2, 0, 0, 0, 0, 1}, net.HardwareAddr{2, 0, 0, 0, 0, 2}
		if s.Server {
			src, dst = dst, src
			sport, dport = dport, sport
			sm, dm = dm, sm
		}
		eth := &layers.Ethernet{SrcMAC: sm, DstMAC: dm, EthernetType: layers.EthernetTypeIPv4}
		ip := &layers.IPv4{Version: 4, IHL: 5, TTL: s.TTL, Id: uint16(i + 1), SrcIP: src, DstIP: dst, Protocol: layers.IPProtocolTCP}
		ip.Options = s.IPOptions
		t := &layers.TCP{SrcPort: layers.TCPPort(sport), DstPort: layers.TCPPort(dport), Seq: s.Seq, Ack: s.Ack, Window: s.Window, Options: s.Options, SYN: strings.Contains(s.Flags, "S"), ACK: strings.Contains(s.Flags, "A"), FIN: strings.Contains(s.Flags, "F"), RST: strings.Contains(s.Flags, "R"), PSH: strings.Contains(s.Flags, "P"), URG: strings.Contains(s.Flags, "U"), Urgent: s.UrgentPointer, ECE: strings.Contains(s.Flags, "E"), CWR: strings.Contains(s.Flags, "C")}
		t.SetNetworkLayerForChecksum(ip)
		b := gopacket.NewSerializeBuffer()
		var network gopacket.SerializableLayer = ip
		if s.IPv6 {
			eth.EthernetType = layers.EthernetTypeIPv6
			source, dest := net.ParseIP("fd00::1"), net.ParseIP("fd00::2")
			if s.Server {
				source, dest = dest, source
			}
			v6 := &layers.IPv6{Version: 6, HopLimit: s.TTL, NextHeader: layers.IPProtocolTCP, SrcIP: source, DstIP: dest}
			network = v6
			t.SetNetworkLayerForChecksum(v6)
		}
		if e := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, eth, network, t, gopacket.Payload(s.Payload)); e != nil {
			return nil, e
		}
		raw := append([]byte(nil), b.Bytes()...)
		if len(raw)-14 > 65535 {
			return nil, fmt.Errorf("fixture exceeds IPv4 total length")
		}
		if s.BadChecksum {
			checksumAt := 14 + int(ip.IHL)*4 + 16
			if s.IPv6 {
				checksumAt = 14 + 40 + 16
			}
			raw[checksumAt] ^= 1
		}
		if s.BadIPChecksum && len(raw) > 24 {
			raw[24] ^= 1
		}
		out = append(out, Fixture{raw, gopacket.CaptureInfo{Timestamp: time.Unix(1700000000, int64(i)*1000000).UTC(), Length: len(raw), CaptureLength: len(raw)}})
	}
	return out, nil
}
