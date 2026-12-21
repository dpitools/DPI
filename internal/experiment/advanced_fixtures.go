package experiment

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"io"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"medodpi/internal/protocol/quicengine"
	"net"
	"time"
)

type advancedArtifacts struct {
	Input, Baseline                 []byte
	CandidateFrames, BaselineFrames []Fixture
	Protocol                        string
	SegmentSize                     int
	Observe                         func(differential.Report) any
}

func tlsRecords(body []byte, split int, mixed bool) []byte {
	out := []byte{}
	index := 0
	for len(body) > 0 {
		n := min(16384, len(body))
		if index == 0 && split > 0 {
			n = min(n, split)
		}
		version := byte(3)
		if mixed && index%2 == 0 {
			version = 1
		}
		out = append(out, 22, 3, version, byte(n>>8), byte(n))
		out = append(out, body[:n]...)
		body = body[n:]
		index++
	}
	return out
}
func tcpFrames(c Config, input []byte, segment int) ([]Fixture, error) {
	if segment < 1 {
		segment = 1460
	}
	if (len(input)+segment-1)/segment > 11997 {
		return nil, fmt.Errorf("TCP fixture exceeds 12000 packet bound")
	}
	specs := []Spec{
		{Seq: c.Seq - 1, Flags: "S", TTL: 64, Window: c.Window},
		{Seq: c.Ack - 1, Ack: c.Seq, Flags: "SA", TTL: 64, Window: c.Window, Server: true},
		{Seq: c.Seq, Ack: c.Ack, Flags: "A", TTL: 64, Window: c.Window},
	}
	if segment < 1 {
		segment = 1460
	}
	seq := c.Seq
	for len(input) > 0 {
		n := min(segment, len(input))
		p := common(c)
		p.Seq = seq
		p.Payload = append([]byte(nil), input[:n]...)
		specs = append(specs, p)
		seq += uint32(n)
		input = input[n:]
	}
	return Encode(specs)
}
func udpFrames(payload []byte, port uint16) ([]Fixture, error) {
	if len(payload) > 65507 {
		return nil, fmt.Errorf("UDP artifact exceeds datagram bound")
	}
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.IPv4(10, 10, 1, 2), DstIP: net.IPv4(10, 10, 2, 2)}
	udp := &layers.UDP{SrcPort: 40000, DstPort: layers.UDPPort(port)}
	udp.SetNetworkLayerForChecksum(ip)
	eth := &layers.Ethernet{SrcMAC: net.HardwareAddr{2, 0, 0, 0, 0, 1}, DstMAC: net.HardwareAddr{2, 0, 0, 0, 0, 2}, EthernetType: layers.EthernetTypeIPv4}
	buf := gopacket.NewSerializeBuffer()
	if e := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, eth, ip, udp, gopacket.Payload(payload)); e != nil {
		return nil, e
	}
	raw := append([]byte(nil), buf.Bytes()...)
	return []Fixture{{Bytes: raw, Info: gopacket.CaptureInfo{Timestamp: time.Unix(1700000000, 0).UTC(), Length: len(raw), CaptureLength: len(raw)}}}, nil
}
func fixturesPCAP(frames []Fixture) ([]byte, error) {
	var b bytes.Buffer
	w := pcapgo.NewWriterNanos(&b)
	if e := w.WriteFileHeader(262144, layers.LinkTypeEthernet); e != nil {
		return nil, e
	}
	for _, f := range frames {
		if e := w.WritePacket(f.Info, f.Bytes); e != nil {
			return nil, e
		}
	}
	return b.Bytes(), nil
}
func makeAdvancedArtifacts(c Config) (advancedArtifacts, error) {
	if err := validateConfig(c); err != nil {
		return advancedArtifacts{}, err
	}
	setup := advancedBuilders[c.Method]
	if setup == nil {
		return advancedArtifacts{}, fmt.Errorf("method %d has no offline protocol setup", c.Method)
	}
	a, e := setup(c)
	if e != nil {
		return a, e
	}
	segment := a.SegmentSize

	if c.Input != "" {
		a.Input = []byte(c.Input)
	}
	if c.InputBase64 != "" {
		a.Input, e = base64.StdEncoding.DecodeString(c.InputBase64)
		if e != nil {
			return a, fmt.Errorf("invalid base64 input")
		}
	}
	if c.Method == 35 || c.Method == 36 || c.Method == 47 || c.Method == 48 || c.Method == 49 || c.Method == 50 || c.Method == 54 || (c.Method >= 55 && c.Method <= 57) {
		if c.Method >= 47 && (c.Input != "" || c.InputBase64 != "") {
			// Stream methods consume a request (54) or application bytes (47).
			// Network methods accept complete Ethernet PCAP specimens.
			if c.Method == 47 || c.Method == 54 {
				payload := a.Input
				split := c.SegmentSize
				if split == 0 {
					split = 32
				}
				a, e = streamArtifact(c, payload, split, c.Method == 54)
				return a, e
			}
			// Imported PCAPs cannot retain unrelated generated candidate frames.
			reader, err := pcapgo.NewReader(bytes.NewReader(a.Input))
			if err != nil {
				return a, fmt.Errorf("invalid PCAP: %w", err)
			}
			if reader.LinkType() != layers.LinkTypeEthernet {
				return a, fmt.Errorf("Ethernet PCAP required")
			}
			// A tiny imported file can advertise an enormous packet allocation.
			reader.SetSnaplen(1 << 20)
			a.CandidateFrames = nil
			for {
				raw, ci, err := reader.ReadPacketData()
				if err == io.EOF && ci.CaptureLength > 0 {
					err = io.ErrUnexpectedEOF
				}
				if err == io.EOF {
					break
				}
				if err != nil {
					return a, err
				}
				if len(a.CandidateFrames) >= 12000 {
					return a, fmt.Errorf("packet bound exceeded")
				}
				a.CandidateFrames = append(a.CandidateFrames, Fixture{Bytes: append([]byte(nil), raw...), Info: ci})
			}
		}
		a.Baseline, e = fixturesPCAP(a.BaselineFrames)
		if e == nil && len(a.Input) == 0 {
			a.Input, e = fixturesPCAP(a.CandidateFrames)
		}
		return a, e
	}
	if len(a.Input) > 1<<20 {
		return a, fmt.Errorf("artifact exceeds 1 MiB")
	}
	if a.Protocol == "DNS" && c.Transport == "tcp" {
		wrap := func(b []byte) []byte { return append([]byte{byte(len(b) >> 8), byte(len(b))}, b...) }
		// Custom input is already in its declared wire format.
		a.Baseline = wrap(a.Baseline)
		if c.Input == "" && c.InputBase64 == "" {
			a.Input = wrap(a.Input)
		}
	}
	if (a.Protocol == "DNS" && c.Transport != "tcp") || a.Protocol == "QUIC" {
		port := uint16(53)
		if a.Protocol == "QUIC" {
			port = 443
		}
		a.BaselineFrames, e = udpFrames(a.Baseline, port)
		if e == nil {
			a.CandidateFrames, e = udpFrames(a.Input, port)
		}
	} else {
		a.BaselineFrames, e = tcpFrames(c, a.Baseline, 1460)
		if e == nil {
			a.CandidateFrames, e = tcpFrames(c, a.Input, segment)
		}
	}
	if e == nil && c.Method >= 51 && c.Method <= 53 {
		a.Input, e = reconstructedBytes(a.CandidateFrames)
		if e == nil {
			a.Baseline, e = reconstructedBytes(a.BaselineFrames)
		}
	}
	return a, e
}

// Each method registers its own setup in methodNN.go. Transport encoding,
// artifact preservation and protocol parsers remain shared.
var advancedBuilders = map[int]func(Config) (advancedArtifacts, error){}

func registerAdvanced(id int, setup func(Config) (advancedArtifacts, error)) {
	if id < 24 || id > MethodCount || id == 42 || setup == nil || advancedBuilders[id] != nil {
		panic(fmt.Sprintf("invalid or duplicate advanced implementation %d", id))
	}
	advancedBuilders[id] = setup
}
func quicBaseline() ([]byte, error) {
	hello, err := quicengine.QUICClientHello("example.test")
	if err != nil {
		return nil, err
	}
	frame, err := quicengine.CryptoFrame(0, hello)
	if err != nil {
		return nil, err
	}
	return quicengine.BuildInitial([]byte{0x83, 0x94, 0xc8, 0xf0, 0x3e, 0x51, 0x57, 0x08}, []byte{0xa1, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7, 0xa8}, 2, frame)
}
func tlsArtifact(c Config, padding int) (advancedArtifacts, []byte, error) {
	host := c.Hostname
	if host == "" {
		host = "example.test"
	}
	hello, err := packet.BuildClientHello(host, padding)
	if err != nil {
		return advancedArtifacts{}, nil, err
	}
	baseline, err := packet.BuildClientHello(host, 0)
	if err != nil {
		return advancedArtifacts{}, nil, err
	}
	return advancedArtifacts{Protocol: "TLS", Baseline: tlsRecords(baseline, 0, false), SegmentSize: c.SegmentSize}, hello, nil
}
