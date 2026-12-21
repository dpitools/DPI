package method01

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"strings"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

// BuildProbe derives a wholly old sequence range from the current server ACK
// and this payload's length. Its last byte is ACK-1, independent of future
// receive-window growth. No arbitrary constant offset is used.
func BuildProbe(state *flow.Flow, client, server string, payload []byte, mtu int) ([]byte, Analysis, error) {
	var a Analysis
	if state == nil || !state.Handshake || state.State != "ESTABLISHED" || state.Resets != 0 || len(payload) < 1 || len(payload) > 512 {
		return nil, a, fmt.Errorf("need a fresh captured connection and 1–512 controlled bytes")
	}
	ch, cp, e := net.SplitHostPort(client)
	if e != nil {
		return nil, a, e
	}
	sh, sp, e := net.SplitHostPort(server)
	if e != nil {
		return nil, a, e
	}
	if state.Client != "["+ch+"]:"+cp || state.Server != "["+sh+"]:"+sp {
		return nil, a, fmt.Errorf("captured connection tuple mismatch")
	}
	c, s := state.Directions[0], state.Directions[1]
	if c.Initial == nil || s.Initial == nil || c.Next == nil || s.Next == nil || s.EffectiveWindow == nil || *c.Next != *c.Initial+1 || *s.Next != *s.Initial+1 || s.Ack != *c.Next {
		return nil, a, fmt.Errorf("connection state is missing or already carries data")
	}
	seq := s.Ack - uint32(len(payload))
	a = Classify(Segment{Sequence: seq, PayloadLength: uint32(len(payload))}, &Window{Next: s.Ack, Size: *s.EffectiveWindow, Scale: s.Scale, Evidence: "INFERRED from current connection handshake; SYN window unscaled"})
	if a.Acceptable == nil || *a.Acceptable {
		return nil, a, fmt.Errorf("candidate is not outside the observed window")
	}
	options := []layers.TCPOption{}
	if c.TimestampOffered && s.TimestampOffered {
		if c.TSRecent == nil || s.TSRecent == nil {
			return nil, a, fmt.Errorf("missing negotiated timestamps")
		}
		b := make([]byte, 8)
		binary.BigEndian.PutUint32(b, *c.TSRecent)
		binary.BigEndian.PutUint32(b[4:], *s.TSRecent)
		options = append(options, layers.TCPOption{OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: b})
	}
	ca, _ := net.ResolveTCPAddr("tcp4", client)
	sa, _ := net.ResolveTCPAddr("tcp4", server)
	if ca == nil || sa == nil {
		return nil, a, fmt.Errorf("invalid IPv4 tuple")
	}
	raw, err := serialize(ca.IP, sa.IP, uint16(ca.Port), uint16(sa.Port), seq, *s.Next, c.Window, "PA", options, append([]byte(nil), payload...))
	if err != nil {
		return nil, a, err
	}
	if len(raw) > mtu {
		return nil, a, fmt.Errorf("probe exceeds interface MTU")
	}
	if err := ValidatePacket(raw, payload); err != nil {
		return nil, a, err
	}
	return raw, a, nil
}
func serialize(src, dst net.IP, sp, dp uint16, seq, ack uint32, window uint16, flags string, options []layers.TCPOption, payload []byte) ([]byte, error) {
	t := &layers.TCP{SrcPort: layers.TCPPort(sp), DstPort: layers.TCPPort(dp), Seq: seq, Ack: ack, Window: window, ACK: strings.Contains(flags, "A"), PSH: strings.Contains(flags, "P"), SYN: strings.Contains(flags, "S"), FIN: strings.Contains(flags, "F"), Options: options}
	var ip gopacket.SerializableLayer
	if src.To4() != nil && dst.To4() != nil {
		v := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, SrcIP: src.To4(), DstIP: dst.To4(), Protocol: layers.IPProtocolTCP, Flags: layers.IPv4DontFragment}
		ip = v
		if e := t.SetNetworkLayerForChecksum(v); e != nil {
			return nil, e
		}
	} else {
		v := &layers.IPv6{Version: 6, HopLimit: 64, SrcIP: src.To16(), DstIP: dst.To16(), NextHeader: layers.IPProtocolTCP}
		ip = v
		if e := t.SetNetworkLayerForChecksum(v); e != nil {
			return nil, e
		}
	}
	b := gopacket.NewSerializeBuffer()
	if e := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, t, gopacket.Payload(payload)); e != nil {
		return nil, e
	}
	return append([]byte(nil), b.Bytes()...), nil
}
func ValidatePacket(raw, payload []byte) error {
	if len(raw) < 40 {
		return fmt.Errorf("short packet")
	}
	kind := layers.LayerTypeIPv4
	if raw[0]>>4 == 6 {
		kind = layers.LayerTypeIPv6
	}
	p := gopacket.NewPacket(raw, kind, gopacket.Default)
	t, ok := p.Layer(layers.LayerTypeTCP).(*layers.TCP)
	if !ok || !bytes.Equal(t.Payload, payload) || p.ErrorLayer() != nil {
		return fmt.Errorf("invalid TCP framing or copied bytes")
	}
	if ip, ok := p.Layer(layers.LayerTypeIPv4).(*layers.IPv4); ok {
		if packet.Sum(ip.Contents) != 0 || packet.TCPChecksum(ip.SrcIP, ip.DstIP, append(append([]byte(nil), t.Contents...), t.Payload...)) != 0 {
			return fmt.Errorf("invalid IPv4/TCP checksum")
		}
	}
	if ip, ok := p.Layer(layers.LayerTypeIPv6).(*layers.IPv6); ok {
		if packet.TCPChecksum(ip.SrcIP, ip.DstIP, append(append([]byte(nil), t.Contents...), t.Payload...)) != 0 {
			return fmt.Errorf("invalid IPv6 TCP checksum")
		}
	}
	return nil
}
