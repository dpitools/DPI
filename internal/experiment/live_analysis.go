package experiment

import (
	"context"
	"encoding/hex"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"strings"

	"medodpi/internal/flow"
	"medodpi/internal/packet"
)

type LivePayload struct {
	SHA256 string
	Length int
	Bytes  []byte `json:"-"`
}

type LivePacketAnalysis struct {
	TCPPacketHashes                                               map[string]int
	Packets, TCPHandshakes, SYNDataPackets, UrgentPackets, Resets int
	Retransmissions, OutOfOrder                                   uint64
	ClientPayloads                                                []LivePayload
	MSSAdvertisements                                             []uint16
	ClientMSSAdvertisements, ServerMSSAdvertisements              []uint16
	ClientTCPSegmentLengths                                       []int
	FastOpenCookieRequests                                        int
	ProtocolReports                                               []any
	OperationObserved                                             bool
	OperationEvidence                                             string
	EvidenceBoundary                                              string
}

// AnalyzeLivePackets consumes decoded actual capture bytes. Generated fixtures
// and parser comparisons from the offline workbench are never used as input.
func AnalyzeLivePackets(c Config, packets []*packet.Packet, flows []*flow.Flow) LivePacketAnalysis {
	out := LivePacketAnalysis{TCPPacketHashes: map[string]int{}, Packets: len(packets), EvidenceBoundary: "Client capture only. Receive-window and TCP state are inferred from observed traffic; encrypted application data is not decrypted."}
	desc, _ := MethodByID(c.Method)
	protocol := desc.Protocol
	for _, prefix := range []string{"HTTP", "TLS", "DNS", "QUIC"} {
		if strings.HasPrefix(protocol, prefix) {
			protocol = prefix
			break
		}
	}
	for _, f := range flows {
		if f.Handshake {
			out.TCPHandshakes++
		}
		for _, d := range f.Directions {
			out.Retransmissions += d.Retransmissions
			out.OutOfOrder += d.OutOfOrder
		}
		if f.Transport != "TCP" {
			continue
		}
		for _, stream := range f.Stream("first") {
			if stream.Direction != 0 || stream.Gaps > 0 || stream.Truncated || stream.Bytes == 0 {
				continue
			}
			bytes, err := hex.DecodeString(strings.ReplaceAll(stream.Hex, " ", ""))
			if err != nil {
				continue
			}
			out.ClientPayloads = append(out.ClientPayloads, LivePayload{SHA256: hashBytes(bytes), Length: len(bytes), Bytes: bytes})
			if protocol == "TLS" || protocol == "HTTP" || protocol == "DNS" {
				transport := "tcp"
				if report, err := AnalyzeProtocol(context.Background(), protocol, bytes, nil, transport); err == nil {
					out.ProtocolReports = append(out.ProtocolReports, report)
				}
			}
		}
	}
	clients := map[string]bool{}
	for _, f := range flows {
		clients[f.Client] = true
	}
	for _, p := range packets {
		decoded := gopacket.NewPacket(p.Raw, layers.LinkType(p.LinkType), gopacket.Default)
		if t, ok := decoded.Layer(layers.LayerTypeTCP).(*layers.TCP); ok {
			b := append(append([]byte(nil), t.LayerContents()...), t.LayerPayload()...)
			out.TCPPacketHashes[hashBytes(b)]++
		}
		client := clients[fmt.Sprintf("[%s]:%d", p.Source, p.SrcPort)]
		if strings.Contains(p.Flags, "R") {
			out.Resets++
		}
		if p.MSS != nil && strings.Contains(p.Flags, "S") {
			out.MSSAdvertisements = append(out.MSSAdvertisements, *p.MSS)
			if client {
				out.ClientMSSAdvertisements = append(out.ClientMSSAdvertisements, *p.MSS)
			} else {
				out.ServerMSSAdvertisements = append(out.ServerMSSAdvertisements, *p.MSS)
			}
		}
		if client && p.HeaderLength > 0 && p.PayloadLength > 0 {
			out.ClientTCPSegmentLengths = append(out.ClientTCPSegmentLengths, p.PayloadLength)
		}
		if client && strings.Contains(p.Flags, "S") && p.TFO != nil && p.TFO.Valid && len(p.TFO.Cookie) == 0 {
			out.FastOpenCookieRequests++
		}
		if client && strings.Contains(p.Flags, "S") && p.PayloadLength > 0 {
			out.SYNDataPackets++
		}
		if client && strings.Contains(p.Flags, "U") {
			out.UrgentPackets++
		}
		if p.HeaderLength == 0 && client && len(p.Payload) > 0 {
			out.ClientPayloads = append(out.ClientPayloads, LivePayload{SHA256: hashBytes(p.Payload), Length: len(p.Payload), Bytes: p.Payload})
			if (protocol == "DNS" || protocol == "QUIC") && len(out.ProtocolReports) < 32 {
				if report, err := AnalyzeProtocol(context.Background(), protocol, p.Payload, nil, "udp"); err == nil {
					out.ProtocolReports = append(out.ProtocolReports, report)
				}
			}
		}
	}
	return out
}

// ValidateLiveObservation verifies the operation independently of whether an
// HTTP/TLS/DNS application accepted it. Rejection can be an expected test result.
func ValidateLiveObservation(c Config, a LivePacketAnalysis, endpoint *EndpointObservation) LivePacketAnalysis {
	a.OperationEvidence = "The captured traffic has not established the selected method operation"
	if endpoint == nil {
		return a
	}
	if rawTCPMethod(c.Method) {
		evidence, ok := endpoint.MethodEvidence.(*rawTCPEvidence)
		if !ok || evidence.Plan.Method != c.Method || evidence.Plan.Variant != c.Variant || evidence.Transmitted != len(evidence.Plan.Packets) || evidence.Transmitted == 0 {
			return a
		}
		required := map[string]int{}
		for _, hash := range evidence.Plan.PacketSHA256 {
			required[hash]++
		}
		a.OperationObserved = true
		for hash, count := range required {
			if a.TCPPacketHashes[hash] < count {
				a.OperationObserved = false
			}
		}
		a.OperationEvidence = fmt.Sprintf("Method-specific candidate packets: %d; successful raw sends: %d; every expected TCP header/payload/checksum hash captured with required multiplicity: %t. Application delivery is reported separately.", len(evidence.Plan.Packets), evidence.Transmitted, a.OperationObserved)
		return a
	}
	switch c.Method {
	case 55:
		a.OperationObserved = (c.Variant == 0 && a.TCPHandshakes > 0 && a.UrgentPackets == 0) || (c.Variant == 2 && a.UrgentPackets > 0)
		a.OperationEvidence = fmt.Sprintf("Captured urgent packets: %d; control variant: %t", a.UrgentPackets, c.Variant == 0)
	case 56:
		a.OperationObserved = (c.Variant == 0 || c.Variant == 2) && a.TCPHandshakes > 0 || c.Variant == 3 && a.FastOpenCookieRequests > 0
		a.OperationEvidence = fmt.Sprintf("Captured Fast Open cookie requests: %d; SYN packets with data: %d; MSG_FASTOPEN alone does not prove SYN-data delivery", a.FastOpenCookieRequests, a.SYNDataPackets)
	case 57:
		cfg := tcpResearchConfig(c)
		client, server := uint16(1200), uint16(1200)
		if cfg.ClientMSS != nil {
			client = *cfg.ClientMSS
		}
		if cfg.ServerMSS != nil {
			server = *cfg.ServerMSS
		}
		clientSeen, serverSeen := false, false
		for _, mss := range a.ClientMSSAdvertisements {
			clientSeen = clientSeen || mss == client
		}
		for _, mss := range a.ServerMSSAdvertisements {
			serverSeen = serverSeen || mss == server
		}
		a.OperationObserved = clientSeen && serverSeen && a.TCPHandshakes > 0
		a.OperationEvidence = fmt.Sprintf("Captured MSS advertisements %v; requested client/server %d/%d. Payload segmentation is a separate observation.", a.MSSAdvertisements, client, server)
	case 42:
		if migration, ok := endpoint.MethodEvidence.(*quicMigrationEvidence); ok {
			a.OperationObserved = migration.PathValidated && migration.ConnectionContinuous && migration.ApplicationContinuous
		}
	default:
		// Compare actual captured stream/datagram bytes with the bytes the method
		// adapter wrote. For h2c, subsequent SETTINGS ACK frames may follow input.
		expected := endpoint.WireInput
		if len(expected) > 0 {
			for _, payload := range a.ClientPayloads {
				if len(payload.Bytes) >= len(expected) && hashBytes(payload.Bytes[:len(expected)]) == hashBytes(expected) {
					a.OperationObserved = true
					break
				}
			}
		}
		a.OperationEvidence = fmt.Sprintf("Method-written bytes: %d; expected SHA256: %s; matching captured client bytes: %t", len(expected), hashBytes(expected), a.OperationObserved)
	}
	if c.Method == 37 && c.Variant == 0 {
		headerSplit := len(a.ClientTCPSegmentLengths) > 0 && a.ClientTCPSegmentLengths[0] < 5
		a.OperationObserved = a.OperationObserved && headerSplit
		a.OperationEvidence += fmt.Sprintf("; first captured TCP payload lengths %v; TLS record header split observed: %t", a.ClientTCPSegmentLengths, headerSplit)
	}
	return a
}

type quicMigrationEvidence struct{ PathValidated, ConnectionContinuous, ApplicationContinuous bool }
