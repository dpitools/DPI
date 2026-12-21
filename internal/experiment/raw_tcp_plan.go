package experiment

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"reflect"
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

// RawTCPLifecycle requires a second approval using the candidate's CURRENT
// connection, rather than reusing the closed baseline connection's state.
type RawTCPLifecycle interface {
	ObserveTCP(context.Context, string, string) (*flow.Flow, error)
	ApproveTCP(context.Context, RawTCPPlan) error
}

type RawTCPPlan struct {
	Method, Variant int
	Client, Server  string
	ExternalTarget  bool
	ObservedAt      time.Time
	State           *flow.Flow
	Config          Config
	Packets         [][]byte
	PacketSHA256    []string
}

func rawTCPMethod(id int) bool {
	switch id {
	case 1, 2, 3, 4, 5, 6, 9, 10, 20, 21, 22, 47, 54:
		return true
	}
	return false
}

func rawTCPRequirements(c Config) []string {
	if c.Method == 3 && c.Variant == 2 {
		return []string{"corrupt IPv4 checksum requires a link-layer adapter; Linux IP_HDRINCL repairs that checksum"}
	}
	if c.Method == 5 && (c.Variant == 5 || c.Variant >= 7) {
		return []string{"selected PAWS variant requires handshake option control, rather than post-handshake insertion"}
	}
	if c.Method == 47 && c.Variant == 8 {
		return []string{"simultaneous-flow variant requires two independently captured candidate connections"}
	}
	return nil
}

func rawTCPSpecs(c Config, state *flow.Flow) ([]Spec, error) {
	if !rawTCPMethod(c.Method) || state == nil || !state.Handshake || state.State != "ESTABLISHED" || state.Resets != 0 {
		return nil, fmt.Errorf("raw TCP plan requires a supported method and an established current connection")
	}
	if missing := rawTCPRequirements(c); len(missing) != 0 {
		return nil, fmt.Errorf("%s", strings.Join(missing, "; "))
	}
	client, server := state.Directions[0], state.Directions[1]
	if client.Next == nil || server.Next == nil || client.Initial == nil || server.Initial == nil || server.EffectiveWindow == nil || *server.EffectiveWindow == 0 {
		return nil, fmt.Errorf("capture lacks current sequence numbers or effective peer window")
	}
	// Only pristine candidate connections are supported: no stale ACK, payload,
	// FIN or retransmission may be hidden by the plan's baseline measurements.
	if *client.Next != *client.Initial+1 || *server.Next != *server.Initial+1 {
		return nil, fmt.Errorf("candidate has already carried data; recapture a fresh connection")
	}
	c.Seq, c.Ack = *client.Next, *server.Next
	c.specified = map[string]bool{"seq": true, "ack": true, "window": true, "tsval": true}
	c.Window, c.Scale = server.Window, 0
	// A SYN window is never scaled. Use the effective observed window directly
	// for insertion calculations, then restore the CLIENT advertisement below.
	var specs []Spec
	if c.Method == 47 || c.Method == 54 {
		var a advancedArtifacts
		var err error
		if c.Method == 47 {
			a, err = method47(c)
		} else {
			a, err = method54(c)
		}
		if err != nil {
			return nil, err
		}
		for _, frame := range a.CandidateFrames {
			p := gopacket.NewPacket(frame.Bytes, layers.LayerTypeEthernet, gopacket.Default)
			t, ok := p.Layer(layers.LayerTypeTCP).(*layers.TCP)
			if !ok || t.SYN || len(t.Payload) == 0 {
				continue
			}
			specs = append(specs, Spec{Seq: t.Seq, Ack: t.Ack, Flags: "PA", TTL: 64, Payload: append([]byte(nil), t.Payload...)})
		}
	} else {
		specs = builders[c.Method](c)
		if c.Method == 1 || c.Method == 9 {
			// These method planners define their own sequence relationship.
			if c.Method == 1 && c.Variant <= 1 {
				specs[0].Seq = c.Seq + *server.EffectiveWindow + uint32(c.Variant)
			}
			if c.Method == 9 && c.Variant != 1 {
				specs[0].Seq = c.Seq + *server.EffectiveWindow + 1
			}
		}
	}
	if len(specs) == 0 || len(specs) > 256 {
		return nil, fmt.Errorf("raw TCP packet limit exceeded or empty plan")
	}
	for i := range specs {
		p := &specs[i]
		if p.Server || p.IPv6 || p.BadIPChecksum || strings.Contains(p.Flags, "S") {
			return nil, fmt.Errorf("plan requires a separate handshake, server-path or link-layer adapter")
		}
		p.Window = client.Window
		if client.TimestampOffered && server.TimestampOffered {
			if client.TSRecent == nil || server.TSRecent == nil {
				return nil, fmt.Errorf("negotiated timestamps are missing from capture")
			}
			data := make([]byte, 8)
			binary.BigEndian.PutUint32(data, *client.TSRecent)
			binary.BigEndian.PutUint32(data[4:], *server.TSRecent)
			if c.Method == 5 {
				// PAWS variants deliberately change TSval; the echo is still live.
				c.TSval = *client.TSRecent
				own := method05(c)[0]
				p.Options = own.Options
				for j := range p.Options {
					if p.Options[j].OptionType == layers.TCPOptionKindTimestamps && len(p.Options[j].OptionData) == 8 {
						binary.BigEndian.PutUint32(p.Options[j].OptionData[4:], *server.TSRecent)
					}
				}
			} else {
				p.Options = append(p.Options, layers.TCPOption{OptionType: layers.TCPOptionKindTimestamps, OptionLength: 10, OptionData: data})
			}
		} else if c.Method == 5 {
			return nil, fmt.Errorf("PAWS experiment requires timestamps negotiated by both endpoints")
		}
	}
	return specs, nil
}

func BuildRawTCPPlan(c Config, state *flow.Flow, client, server string) (RawTCPPlan, error) {
	return buildRawTCPPlan(c, state, client, server, false)
}

// BuildBrowserRawTCPPlan builds a packet for the current connection to the
// explicitly authorized HTTPS endpoint selected in the browser workflow.
func BuildBrowserRawTCPPlan(c Config, state *flow.Flow, client, server string) (RawTCPPlan, error) {
	return buildRawTCPPlan(c, state, client, server, true)
}

func buildRawTCPPlan(c Config, state *flow.Flow, client, server string, external bool) (RawTCPPlan, error) {
	p := RawTCPPlan{Method: c.Method, Variant: c.Variant, Client: client, Server: server, ExternalTarget: external, ObservedAt: time.Now().UTC(), Config: c}
	if state == nil || state.Client != bracketEndpoint(client) || state.Server != bracketEndpoint(server) {
		return p, fmt.Errorf("candidate tuple does not match captured connection")
	}
	p.State = state.Snapshot()
	specs, err := rawTCPSpecs(c, p.State)
	if err != nil {
		return p, err
	}
	for _, spec := range specs {
		var raw []byte
		var err error
		if external {
			raw, err = serializeBrowserTCP(spec, client, server)
		} else {
			raw, err = serializeOwnedTCP(spec, client, server)
		}
		if err != nil {
			return p, err
		}
		p.Packets = append(p.Packets, raw)
		p.PacketSHA256 = append(p.PacketSHA256, hashBytes(raw[20:]))
	}
	return p, nil
}

func serializeBrowserTCP(s Spec, client, server string) ([]byte, error) {
	c, err := net.ResolveTCPAddr("tcp4", client)
	if err != nil {
		return nil, err
	}
	d, err := net.ResolveTCPAddr("tcp4", server)
	if err != nil {
		return nil, err
	}
	if c.IP.To4() == nil || d.IP.To4() == nil || c.Port < 1 || d.Port < 1 || c.Port == d.Port {
		return nil, fmt.Errorf("browser raw packet requires the captured IPv4 connection tuple")
	}
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: s.TTL, SrcIP: c.IP.To4(), DstIP: d.IP.To4(), Protocol: layers.IPProtocolTCP}
	t := &layers.TCP{SrcPort: layers.TCPPort(c.Port), DstPort: layers.TCPPort(d.Port), Seq: s.Seq, Ack: s.Ack, Window: s.Window, Options: s.Options, FIN: strings.Contains(s.Flags, "F"), RST: strings.Contains(s.Flags, "R"), ACK: strings.Contains(s.Flags, "A"), PSH: strings.Contains(s.Flags, "P")}
	if err := t.SetNetworkLayerForChecksum(ip); err != nil {
		return nil, err
	}
	b := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, t, gopacket.Payload(s.Payload)); err != nil {
		return nil, err
	}
	raw := append([]byte(nil), b.Bytes()...)
	if len(raw) > 65535 {
		return nil, fmt.Errorf("raw packet exceeds IPv4 bounds")
	}
	if s.BadChecksum {
		raw[36] ^= 1
	}
	return raw, nil
}

func bracketEndpoint(address string) string {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return ""
	}
	return "[" + host + "]:" + port
}

func serializeOwnedTCP(s Spec, client, server string) ([]byte, error) {
	c, err := net.ResolveTCPAddr("tcp4", client)
	if err != nil {
		return nil, err
	}
	d, err := net.ResolveTCPAddr("tcp4", server)
	if err != nil {
		return nil, err
	}
	if !c.IP.Equal(net.IPv4(127, 0, 0, 1)) || !d.IP.Equal(c.IP) || c.Port < 1 || d.Port < 1 || c.Port == d.Port {
		return nil, fmt.Errorf("raw sender only accepts exact owned loopback sockets")
	}
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: s.TTL, SrcIP: c.IP.To4(), DstIP: d.IP.To4(), Protocol: layers.IPProtocolTCP}
	t := &layers.TCP{SrcPort: layers.TCPPort(c.Port), DstPort: layers.TCPPort(d.Port), Seq: s.Seq, Ack: s.Ack, Window: s.Window, Options: s.Options, FIN: strings.Contains(s.Flags, "F"), RST: strings.Contains(s.Flags, "R"), ACK: strings.Contains(s.Flags, "A"), PSH: strings.Contains(s.Flags, "P")}
	if err := t.SetNetworkLayerForChecksum(ip); err != nil {
		return nil, err
	}
	b := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(b, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, ip, t, gopacket.Payload(s.Payload)); err != nil {
		return nil, err
	}
	raw := append([]byte(nil), b.Bytes()...)
	if len(raw) > 65535 {
		return nil, fmt.Errorf("raw packet exceeds IPv4 bounds")
	}
	if s.BadChecksum {
		raw[36] ^= 1
	}
	return raw, nil
}

// ValidateRawTCPPlan independently decodes every serialized packet, checks its
// checksum policy, and recomputes the selected operation from captured state.
func ValidateRawTCPPlan(p RawTCPPlan, now time.Time) error {
	if now.Before(p.ObservedAt) || now.Sub(p.ObservedAt) > 2*time.Second || p.Config.Method != p.Method || p.Config.Variant != p.Variant {
		return fmt.Errorf("stale or mismatched candidate plan")
	}
	expected, err := buildRawTCPPlan(p.Config, p.State, p.Client, p.Server, p.ExternalTarget)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected.Packets, p.Packets) || !reflect.DeepEqual(expected.PacketSHA256, p.PacketSHA256) {
		return fmt.Errorf("serialized packet differs from selected method calculation")
	}
	for _, raw := range p.Packets {
		if len(raw) < 40 || raw[0] != 0x45 || int(binary.BigEndian.Uint16(raw[2:])) != len(raw) || packet.Sum(raw[:20]) != 0 {
			return fmt.Errorf("invalid raw IPv4 framing")
		}
		decoded := gopacket.NewPacket(raw, layers.LayerTypeIPv4, gopacket.Default)
		if decoded.Layer(layers.LayerTypeTCP) == nil {
			return fmt.Errorf("raw plan lacks TCP headers")
		}
		valid := packet.TCPChecksum(net.IP(raw[12:16]), net.IP(raw[16:20]), raw[20:]) == 0
		if valid == (p.Method == 3 && p.Variant != 1 || p.Method == 9 && p.Variant == 2 || p.Method == 10 || p.Method == 20) {
			return fmt.Errorf("unexpected TCP checksum policy")
		}
	}
	return nil
}

type rawTCPEvidence struct {
	Plan                   RawTCPPlan
	Generated, Transmitted int
	ServerReadBytes        int
	ServerReadSHA256       string
	ServerReadError        string
}
