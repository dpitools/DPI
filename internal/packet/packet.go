package packet

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"net"
	"strings"
	"time"
)

type Field struct {
	Name, Value    string
	Offset, Length int
	Children       []Field `json:",omitempty"`
}
type Packet struct {
	Transport                                  string
	DNSQuestions                               []string
	Fragmented, Truncated, DecodeError         bool
	Number                                     uint64
	Timestamp                                  time.Time
	Source, Destination                        string
	SrcPort, DstPort                           uint16
	Protocol, Info, FlowID                     string
	Length, CaptureLength, LinkType, Interface int
	Seq, Ack                                   uint32
	UrgentPointer                              uint16
	MSS                                        *uint16
	TCPOptions                                 []TCPOption
	TFO                                        *FastOpenOption
	OptionErrors                               []string
	IPVersion, IPHeaderLength, IPLength        int
	Flags                                      string
	Window                                     uint16
	Scale                                      *uint8
	TSval, TSecr                               *uint32
	PayloadLength, HeaderLength                int
	TTL                                        uint8
	Checksum                                   string
	IPChecksum                                 string
	MD5Status                                  string
	Fields                                     []Field `json:"-"`
	Warnings, Analysis                         []string
	Raw, Payload                               []byte `json:"-"`
	NetworkSrc, NetworkDst                     net.IP `json:"-"`
}

func F(n string, v any, o, l int) Field {
	return Field{Name: n, Value: fmt.Sprint(v), Offset: o, Length: l}
}
func Sum(b []byte) uint16 {
	var n uint32
	for len(b) > 1 {
		n += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		n += uint32(b[0]) << 8
	}
	for n>>16 > 0 {
		n = (n & 65535) + (n >> 16)
	}
	return ^uint16(n)
}
func TCPChecksum(src, dst net.IP, b []byte) uint16 {
	var h []byte
	if src.To4() != nil {
		h = make([]byte, 12)
		copy(h, src.To4())
		copy(h[4:], dst.To4())
		h[9] = 6
		binary.BigEndian.PutUint16(h[10:], uint16(len(b)))
	} else {
		h = make([]byte, 40)
		copy(h, src.To16())
		copy(h[16:], dst.To16())
		binary.BigEndian.PutUint32(h[32:], uint32(len(b)))
		h[39] = 6
	}
	return Sum(append(h, b...))
}
func Decode(raw []byte, ci gopacket.CaptureInfo, link layers.LinkType, num uint64) *Packet {
	p := &Packet{Number: num, Timestamp: ci.Timestamp, Length: ci.Length, CaptureLength: len(raw), LinkType: int(link), Interface: ci.InterfaceIndex, Raw: append([]byte(nil), raw...), Protocol: "Unknown", Checksum: "unavailable", Warnings: []string{}, Analysis: []string{}}
	p.Fields = []Field{{Name: "Frame", Value: fmt.Sprintf("%d bytes", ci.Length), Length: len(raw), Children: []Field{F("Arrival time", ci.Timestamp.Format(time.RFC3339Nano), 0, 0), F("Capture length", len(raw), 0, 0), F("Interface index", ci.InterfaceIndex, 0, 0)}}}
	d := gopacket.NewPacket(raw, link, gopacket.DecodeOptions{NoCopy: true})
	p.Truncated = d.Metadata().Truncated || ci.CaptureLength < ci.Length
	if e := d.ErrorLayer(); e != nil {
		p.DecodeError = true
		p.Warnings = append(p.Warnings, e.Error().Error())
	}
	offset := 0
	networkOffset := 0
	fragmented := false
	for _, l := range d.Layers() {
		size := len(l.LayerContents())
		node := Field{Name: l.LayerType().String(), Offset: offset, Length: size}
		switch v := l.(type) {
		case *layers.Ethernet:
			p.Source = v.SrcMAC.String()
			p.Destination = v.DstMAC.String()
			node.Children = []Field{F("Destination MAC", v.DstMAC, offset, 6), F("Source MAC", v.SrcMAC, offset+6, 6), F("EtherType", v.EthernetType, offset+12, 2)}
		case *layers.Dot1Q:
			node.Children = []Field{F("VLAN ID", v.VLANIdentifier, offset, 2), F("Priority", v.Priority, offset, 2)}
		case *layers.ARP:
			p.Protocol = "ARP"
			p.Info = fmt.Sprintf("%s -> %s", net.IP(v.SourceProtAddress), net.IP(v.DstProtAddress))
			node.Children = []Field{F("Operation", v.Operation, offset+6, 2), F("Sender address", net.IP(v.SourceProtAddress), 0, 0), F("Target address", net.IP(v.DstProtAddress), 0, 0)}
		case *layers.IPv4:
			networkOffset = offset
			p.IPVersion = 4
			p.IPLength = int(v.Length)
			p.Source = v.SrcIP.String()
			p.Destination = v.DstIP.String()
			p.NetworkSrc = append(net.IP(nil), v.SrcIP...)
			p.NetworkDst = append(net.IP(nil), v.DstIP...)
			p.TTL = v.TTL
			p.Protocol = "IPv4"
			check := "valid"
			if Sum(v.Contents) != 0 {
				check = "invalid"
			}
			p.IPChecksum = check
			fragmented = v.FragOffset > 0 || v.Flags&layers.IPv4MoreFragments != 0
			p.Fragmented = fragmented
			node.Children = []Field{F("Source", v.SrcIP, offset+12, 4), F("Destination", v.DstIP, offset+16, 4), F("TTL", v.TTL, offset+8, 1), F("Identification", v.Id, offset+4, 2), F("Header length", int(v.IHL)*4, offset, 1), F("Total length", v.Length, offset+2, 2), F("Header checksum", check, offset+10, 2), F("Fragment offset", v.FragOffset, offset+6, 2), F("Flags", v.Flags, offset+6, 2)}
			if fragmented {
				p.Warnings = append(p.Warnings, "IP fragmentation observed; transport reassembly incomplete")
			}
		case *layers.IPv6:
			networkOffset = offset
			p.IPVersion = 6
			p.IPLength = 40 + int(v.Length)
			// gopacket 1.1.19 compares the payload length after removing Hop-by-Hop,
			// incorrectly marking a complete ordinary IPv6 packet as truncated.
			if v.HopByHop != nil && v.Length > 0 && !p.DecodeError && len(raw)-offset >= 40+int(v.Length) {
				p.Truncated = ci.CaptureLength < ci.Length
			}
			p.Source = v.SrcIP.String()
			p.Destination = v.DstIP.String()
			p.NetworkSrc = append(net.IP(nil), v.SrcIP...)
			p.NetworkDst = append(net.IP(nil), v.DstIP...)
			p.TTL = v.HopLimit
			p.Protocol = "IPv6"
			node.Children = []Field{F("Source", v.SrcIP, offset+8, 16), F("Destination", v.DstIP, offset+24, 16), F("Hop limit", v.HopLimit, offset+7, 1), F("Next header", v.NextHeader, offset+6, 1)}
		case *layers.IPv6Fragment:
			fragmented = true
			p.Fragmented = true
			p.Warnings = append(p.Warnings, "IPv6 fragment: transport decoding is incomplete")
		case *layers.TCP:
			p.IPHeaderLength = offset - networkOffset
			p.UrgentPointer = v.Urgent
			p.Transport = "TCP"
			p.SrcPort = uint16(v.SrcPort)
			p.DstPort = uint16(v.DstPort)
			p.Seq = v.Seq
			p.Ack = v.Ack
			p.Window = v.Window
			p.HeaderLength = int(v.DataOffset) * 4
			p.Payload = append([]byte(nil), v.Payload...)
			p.PayloadLength = len(v.Payload)
			p.Protocol = "TCP"
			for _, fl := range []struct {
				yes bool
				n   string
			}{{v.FIN, "F"}, {v.SYN, "S"}, {v.RST, "R"}, {v.PSH, "P"}, {v.ACK, "A"}, {v.URG, "U"}, {v.ECE, "E"}, {v.CWR, "C"}} {
				if fl.yes {
					p.Flags += fl.n
				}
			}
			p.Checksum = "unverified (truncated/fragmented)"
			if !fragmented && !p.Truncated && ci.Length == len(raw) && len(p.NetworkSrc) > 0 {
				p.Checksum = "valid"
				if TCPChecksum(p.NetworkSrc, p.NetworkDst, append(append([]byte{}, v.Contents...), v.Payload...)) != 0 {
					p.Checksum = "invalid or TX offload artifact"
				}
			}
			node.Children = []Field{F("Source port", v.SrcPort, offset, 2), F("Destination port", v.DstPort, offset+2, 2), F("Sequence number", v.Seq, offset+4, 4), F("Acknowledgement", v.Ack, offset+8, 4), F("Header length", p.HeaderLength, offset+12, 1), F("Flags", p.Flags, offset+13, 1), F("Advertised window", v.Window, offset+14, 2), F("Checksum", p.Checksum, offset+16, 2), F("Urgent pointer", v.Urgent, offset+18, 2)}
			op := offset + 20
			if len(v.Contents) >= 20 {
				p.TCPOptions, p.OptionErrors = ParseTCPOptions(v.Contents[20:], offset+20)
			} else {
				p.OptionErrors = []string{"truncated TCP header/options"}
			}
			for _, option := range p.TCPOptions {
				if option.Kind == 2 && option.Valid {
					x := binary.BigEndian.Uint16(option.Data)
					p.MSS = &x
				}
				if option.Kind == 34 {
					p.TFO = &FastOpenOption{Cookie: append([]byte(nil), option.Data...), Valid: option.Valid, State: "COOKIE_PRESENT_UNVERIFIED"}
					if len(option.Data) == 0 {
						p.TFO.State = "COOKIE_REQUEST"
					}
				}
			}
			if p.MSS != nil {
				if *p.MSS == 0 {
					p.OptionErrors = append(p.OptionErrors, "zero MSS advertisement")
				}
				if !v.SYN {
					p.OptionErrors = append(p.OptionErrors, "MSS option outside SYN")
				}
			}
			for _, o := range v.Options {
				n := max(int(o.OptionLength), 1)
				node.Children = append(node.Children, F("Option "+o.OptionType.String(), hex.EncodeToString(o.OptionData), op, n))
				op += n
				if o.OptionType == layers.TCPOptionKindWindowScale && len(o.OptionData) == 1 {
					x := o.OptionData[0]
					p.Scale = &x
				}
				if o.OptionType == layers.TCPOptionKindTimestamps && len(o.OptionData) == 8 {
					a, b := binary.BigEndian.Uint32(o.OptionData), binary.BigEndian.Uint32(o.OptionData[4:])
					p.TSval = &a
					p.TSecr = &b
				}
				if o.OptionType == layers.TCPOptionKind(19) {
					p.MD5Status = "STRUCTURAL_OPTION_ONLY_AUTHENTICATION_NOT_VALIDATED"
					if o.OptionLength != 18 || len(o.OptionData) != 16 {
						p.MD5Status = "INVALID_MD5_OPTION_LENGTH"
						p.Warnings = append(p.Warnings, "TCP MD5 option must contain a 16-byte digest (18-byte option)")
					}
				}
			}
			p.Info = fmt.Sprintf("%d -> %d [%s] Seq=%d Ack=%d Win=%d Len=%d", p.SrcPort, p.DstPort, p.Flags, p.Seq, p.Ack, p.Window, p.PayloadLength)
			p.Fields = append(p.Fields, node)
			offset += size
			application(p, v.Payload, offset)
			continue
		case *layers.UDP:
			p.Transport = "UDP"
			p.SrcPort = uint16(v.SrcPort)
			p.DstPort = uint16(v.DstPort)
			p.Payload = append([]byte(nil), v.Payload...)
			p.PayloadLength = len(v.Payload)
			p.Protocol = "UDP"
			p.Info = fmt.Sprintf("%d -> %d Len=%d", p.SrcPort, p.DstPort, len(v.Payload))
			node.Children = []Field{F("Source port", v.SrcPort, offset, 2), F("Destination port", v.DstPort, offset+2, 2), F("Length", v.Length, offset+4, 2), F("Checksum", fmt.Sprintf("0x%04x", v.Checksum), offset+6, 2)}
			p.Fields = append(p.Fields, node)
			offset += size
			application(p, v.Payload, offset)
			continue
		case *layers.DNS:
			p.Protocol = "DNS"
			p.Info = fmt.Sprintf("ID=0x%04x %s", v.ID, v.ResponseCode)
			node.Children = []Field{F("Transaction ID", v.ID, offset, 2), F("Response", v.QR, offset+2, 2), F("Response code", v.ResponseCode, offset+2, 2)}
			for _, q := range v.Questions {
				p.Info += " " + string(q.Name)
				p.DNSQuestions = append(p.DNSQuestions, string(q.Name))
				node.Children = append(node.Children, F("Query "+q.Type.String(), string(q.Name), 0, 0))
			}
			for _, a := range v.Answers {
				value := fmt.Sprintf("%s %s %s TTL=%d", a.Name, a.IP, a.CNAME, a.TTL)
				node.Children = append(node.Children, F("Answer "+a.Type.String(), value, 0, 0))
			}
		case *layers.ICMPv4:
			p.Protocol = "ICMP"
			p.Info = v.TypeCode.String()
			node.Children = []Field{F("Type / code", v.TypeCode, offset, 2)}
		case *layers.ICMPv6:
			p.Protocol = "ICMPv6"
			p.Info = v.TypeCode.String()
			node.Children = []Field{F("Type / code", v.TypeCode, offset, 2)}
		case *layers.DHCPv4:
			p.Protocol = "DHCP"
			p.Info = fmt.Sprintf("Transaction 0x%x", v.Xid)
		default:
			if l.LayerType() == gopacket.LayerTypePayload || l.LayerType() == gopacket.LayerTypeDecodeFailure {
				offset += size
				continue
			}
		}
		p.Fields = append(p.Fields, node)
		offset += size
	}
	return p
}
func application(p *Packet, b []byte, off int) {
	if len(b) == 0 || p.Fragmented {
		return
	}
	if p.Transport == "TCP" && len(b) >= 5 && b[0] >= 20 && b[0] <= 23 && b[1] == 3 && b[2] <= 4 {
		p.Protocol = "TLS"
		p.Info = fmt.Sprintf("TLS record type=%d length=%d", b[0], binary.BigEndian.Uint16(b[3:5]))
		fields, w := TLS(b, off)
		p.Fields = append(p.Fields, Field{Name: "TLS", Offset: off, Length: len(b), Children: fields})
		p.Warnings = append(p.Warnings, w...)
		return
	}
	if p.Transport == "TCP" {
		for _, s := range []string{"GET ", "POST ", "PUT ", "HEAD ", "DELETE ", "OPTIONS ", "PATCH ", "CONNECT ", "HTTP/1."} {
			if strings.HasPrefix(string(b), s) {
				p.Protocol = "HTTP"
				p.Info = strings.SplitN(string(b[:min(len(b), 512)]), "\r\n", 2)[0]
				p.Fields = append(p.Fields, Field{Name: "HTTP/1.x", Offset: off, Length: len(b), Children: []Field{F("Visible content", string(b[:min(len(b), 4096)]), off, min(len(b), 4096))}})
				return
			}
		}
		if strings.HasPrefix(string(b), "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n") {
			p.Protocol = "HTTP/2"
			p.Info = "HTTP/2 connection preface observed"
			return
		}
		if strings.HasPrefix(string(b), "SSH-") {
			p.Protocol = "SSH"
			p.Info = strings.TrimSpace(string(b[:min(len(b), 255)]))
			return
		}
	}
	if p.Protocol == "UDP" && len(b) >= 7 && b[0]&0xc0 == 0xc0 {
		v := binary.BigEndian.Uint32(b[1:5])
		dc := int(b[5])
		if dc <= 20 && len(b) >= 7+dc {
			sc := int(b[6+dc])
			if sc <= 20 && len(b) >= 7+dc+sc {
				p.Protocol = "QUIC"
				p.Info = fmt.Sprintf("Long-header candidate version=0x%x DCID=%s", v, hex.EncodeToString(b[6:6+dc]))
				p.Fields = append(p.Fields, Field{Name: "QUIC long-header candidate", Offset: off, Length: 7 + dc + sc, Children: []Field{F("Version", fmt.Sprintf("0x%x", v), off+1, 4), F("DCID", hex.EncodeToString(b[6:6+dc]), off+6, dc), F("SCID", hex.EncodeToString(b[7+dc:7+dc+sc]), off+7+dc, sc)}})
				p.Warnings = append(p.Warnings, "Header-structure inference; encrypted payload; Initial decryption requires optional TShark")
			}
		}
	}
	if p.Protocol == "UDP" && len(b) >= 20 && binary.BigEndian.Uint32(b[4:8]) == 0x2112a442 && b[0]&0xc0 == 0 {
		p.Protocol = "STUN"
		p.Info = "STUN cookie observed"
	}
}
