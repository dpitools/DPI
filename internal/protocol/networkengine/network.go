// Package networkengine performs bounded offline IP/UDP interpretation. No
// packet is transmitted. Policies are explicit hypotheses, never endpoint claims.
package networkengine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sort"
	"time"

	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"
	"medodpi/internal/protocol/differential"
)

type Header struct {
	Type, Next, Offset, Length int
	Atomic                     bool
}
type Datagram struct {
	Version, Protocol, Declared, Captured, Offset int
	HeaderLength                                  int
	Source, Destination                           string
	Headers                                       []Header
	Fragment                                      bool
	ID                                            uint32
	More                                          bool
	Payload                                       []byte
	Trailing                                      []byte
	Errors                                        []string
}

// ParseIP preserves the network payload and never uses captured Ethernet padding
// to fill a missing IP byte. IPv6 jumbograms, ESP and AH are unsupported.
func ParseIP(raw []byte) Datagram {
	d := Datagram{Captured: len(raw), Headers: []Header{}, Errors: []string{}}
	fail := func(s string) Datagram { d.Errors = append(d.Errors, s); return d }
	if len(raw) == 0 {
		return fail("missing IP header")
	}
	d.Version = int(raw[0] >> 4)
	switch d.Version {
	case 4:
		if len(raw) < 20 {
			return fail("truncated IPv4 header")
		}
		n := int(raw[0]&15) * 4
		d.Declared = int(binary.BigEndian.Uint16(raw[2:]))
		if n < 20 || n > len(raw) || d.Declared < n {
			return fail("invalid IPv4 header/total length")
		}
		d.Source = net.IP(raw[12:16]).String()
		d.Destination = net.IP(raw[16:20]).String()
		d.Protocol = int(raw[9])
		d.HeaderLength = n
		d.ID = uint32(binary.BigEndian.Uint16(raw[4:]))
		bits := binary.BigEndian.Uint16(raw[6:])
		d.Offset = int(bits&0x1fff) * 8
		d.More = bits&0x2000 != 0
		d.Fragment = d.More || d.Offset != 0
		if checksum(raw[:n]) != 0 {
			d.Errors = append(d.Errors, "invalid IPv4 header checksum")
		}
		if d.Declared > len(raw) {
			d.Errors = append(d.Errors, "truncated IP datagram")
		}
		d.Payload = append([]byte(nil), raw[n:min(len(raw), d.Declared)]...)
	case 6:
		if len(raw) < 40 {
			return fail("truncated IPv6 header")
		}
		d.Source = net.IP(raw[8:24]).String()
		d.Destination = net.IP(raw[24:40]).String()
		d.Declared = 40 + int(binary.BigEndian.Uint16(raw[4:]))
		next := int(raw[6])
		pos := 40
		if d.Declared == 40 {
			return fail("IPv6 zero payload length / jumbogram unsupported")
		}
		if d.Declared > len(raw) {
			d.Errors = append(d.Errors, "truncated IP datagram")
		}
		end := min(len(raw), d.Declared)
		for next == 0 || next == 60 || next == 43 || next == 44 {
			if len(d.Headers) >= 16 {
				return fail("extension chain exceeds 16 headers")
			}
			if end-pos < 8 {
				return fail("truncated extension header")
			}
			size := (int(raw[pos+1]) + 1) * 8
			if next == 44 {
				size = 8
			}
			if size > end-pos {
				return fail("extension length exceeds IP boundary")
			}
			h := Header{Type: next, Next: int(raw[pos]), Offset: pos, Length: size}
			if next == 0 && pos != 40 {
				d.Errors = append(d.Errors, "Hop-by-Hop header is not first")
			}
			if next == 44 {
				bits := binary.BigEndian.Uint16(raw[pos+2:])
				d.Offset = int(bits>>3) * 8
				d.More = bits&1 != 0
				d.ID = binary.BigEndian.Uint32(raw[pos+4:])
				d.Fragment = true
				h.Atomic = d.Offset == 0 && !d.More
			}
			d.Headers = append(d.Headers, h)
			next = h.Next
			pos += size
			// Non-initial fragment data is opaque; its first byte is not an EH.
			if d.Fragment && (d.Offset != 0 || d.More) {
				break
			}
		}
		d.Protocol = next
		d.HeaderLength = pos
		d.Payload = append([]byte(nil), raw[pos:end]...)
		if next != 6 && next != 17 && next != 58 && next != 59 {
			d.Errors = append(d.Errors, fmt.Sprintf("unsupported Next Header %d", next))
		}
	default:
		return fail("unsupported IP version")
	}
	if d.Declared > 0 && d.Declared < len(raw) {
		d.Trailing = append([]byte(nil), raw[d.Declared:]...)
	}
	return d
}

func checksum(b []byte) uint16 {
	var sum uint32
	for len(b) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		sum += uint32(b[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}

type UDP struct {
	Declared, Available, IPPayload, Captured int
	Payload, Trailing                        []byte
	Checksum                                 string
	Errors                                   []string
}

func ParseUDP(d Datagram, captureBoundary bool) UDP {
	u := UDP{Available: len(d.Payload), IPPayload: max(0, d.Declared-d.HeaderLength), Captured: d.Captured, Errors: append([]string{}, d.Errors...), Checksum: "unavailable"}
	b := d.Payload
	if d.Fragment && (d.More || d.Offset != 0) {
		u.Errors = append(u.Errors, "fragment requires IP reassembly")
		return u
	}
	if d.Protocol != 17 || len(b) < 8 {
		u.Errors = append(u.Errors, "missing UDP header")
		return u
	}
	u.Declared = int(binary.BigEndian.Uint16(b[4:]))
	end := min(u.Declared, len(b))
	if u.Declared < 8 {
		u.Errors = append(u.Errors, "invalid UDP length; jumbograms unsupported")
		return u
	}
	if u.Declared > len(b) {
		u.Errors = append(u.Errors, "UDP length exceeds available IP payload")
	}
	u.Trailing = append([]byte(nil), b[end:]...)
	if captureBoundary {
		end = len(b)
	}
	u.Payload = append([]byte(nil), b[8:end]...)
	if u.Declared <= len(b) {
		if binary.BigEndian.Uint16(b[6:]) == 0 {
			u.Checksum = "omitted-ipv4"
			if d.Version == 6 {
				u.Checksum = "invalid-zero-ipv6"
				u.Errors = append(u.Errors, u.Checksum)
			}
		} else {
			src, dst := net.ParseIP(d.Source), net.ParseIP(d.Destination)
			pseudo := []byte{}
			if d.Version == 4 {
				pseudo = append(pseudo, src.To4()...)
				pseudo = append(pseudo, dst.To4()...)
				pseudo = append(pseudo, 0, 17, byte(u.Declared>>8), byte(u.Declared))
			} else {
				pseudo = append(pseudo, src.To16()...)
				pseudo = append(pseudo, dst.To16()...)
				pseudo = append(pseudo, 0, 0, byte(u.Declared>>8), byte(u.Declared), 0, 0, 0, 17)
			}
			if checksum(append(pseudo, b[:u.Declared]...)) == 0 {
				u.Checksum = "valid"
			} else {
				u.Checksum = "invalid"
				u.Errors = append(u.Errors, "invalid UDP checksum")
			}
		}
	}
	return u
}

type Range struct{ Start, End int }
type Fragment struct {
	Arrival, Offset int
	More            bool
	Bytes           []byte
	At              time.Time
	Invalid         bool
}
type Group struct {
	Key, Policy                     string
	Fragments                       []Fragment
	Missing                         []Range
	Duplicates, Overlaps, Conflicts int
	Complete, TimedOut              bool
	FinalBoundaryKnown              bool
	Reassembled                     []byte
	Errors                          []string
}

func reassemble(key, policy string, fs []Fragment, now time.Time) Group {
	g := Group{Key: key, Policy: policy, Fragments: fs, Missing: []Range{}, Errors: []string{}}
	values := map[int]byte{}
	final := -1
	maxEnd := 0
	var firstAt, lastAt time.Time
	for _, f := range fs {
		if f.Invalid {
			g.Errors = append(g.Errors, "fragment has invalid or truncated IP framing")
		}
		if firstAt.IsZero() || f.At.Before(firstAt) {
			firstAt = f.At
		}
		if f.At.After(lastAt) {
			lastAt = f.At
		}
		end := f.Offset + len(f.Bytes)
		if end > 65535 || (f.More && (len(f.Bytes) == 0 || len(f.Bytes)%8 != 0)) {
			g.Errors = append(g.Errors, "invalid fragment range/length")
			continue
		}
		if !f.More {
			if final >= 0 && final != end {
				g.Errors = append(g.Errors, "conflicting final boundaries")
			}
			final = end
		}
		duplicate := len(f.Bytes) > 0
		for i, b := range f.Bytes {
			at := f.Offset + i
			old, exists := values[at]
			if exists {
				g.Overlaps++
				if old != b {
					g.Conflicts++
					duplicate = false
				}
			} else {
				duplicate = false
			}
			if !exists || policy == "last-arrival-hypothesis" {
				values[at] = b
			}
		}
		if duplicate {
			g.Duplicates++
		}
		maxEnd = max(maxEnd, end)
	}
	extent := maxEnd
	if final >= 0 {
		extent = max(extent, final)
		if maxEnd > final {
			g.Errors = append(g.Errors, "fragment extends beyond final boundary")
		}
	}
	for i := 0; i < extent; {
		if _, ok := values[i]; ok {
			i++
			continue
		}
		start := i
		for i < extent {
			if _, ok := values[i]; ok {
				break
			}
			i++
		}
		g.Missing = append(g.Missing, Range{start, i})
	}
	g.FinalBoundaryKnown = final >= 0
	g.TimedOut = lastAt.Sub(firstAt) > 30*time.Second || ((final < 0 || len(g.Missing) > 0) && now.Sub(firstAt) > 30*time.Second)
	g.Complete = final >= 0 && len(g.Missing) == 0 && len(g.Errors) == 0 && !g.TimedOut && g.Conflicts == 0
	if policy == "strict" && g.Overlaps > 0 {
		g.Complete = false
		g.Errors = append(g.Errors, "strict policy rejects overlapping fragments (including duplicates)")
	}
	// Ambiguous/missing data never produces a purported complete datagram.
	if g.Complete {
		g.Reassembled = make([]byte, final)
		for i := range g.Reassembled {
			g.Reassembled[i] = values[i]
		}
	}
	return g
}

func Analyze(input []byte, protocol, profile string) differential.Result {
	r := differential.NewResult(protocol, profile, "MedoDPI bounded IP/UDP engine", len(input))
	if len(input) > 1<<20 {
		r.Error(0, "input exceeds 1 MiB")
		return r
	}
	if profile != "strict" && profile != "last-arrival-hypothesis" && profile != "capture-boundary-hypothesis" {
		r.Error(0, "unknown network profile")
		return r
	}
	reader, err := pcapgo.NewReader(bytes.NewReader(input))
	if err != nil {
		r.Error(0, err.Error())
		return r
	}
	if reader.LinkType() != layers.LinkTypeEthernet {
		r.Error(0, "Ethernet PCAP required")
		return r
	}
	// The file header is untrusted; bound allocation before ReadPacketData.
	reader.SetSnaplen(1 << 20)
	packets := []Datagram{}
	udps := []UDP{}
	groups := map[string][]Fragment{}
	var latest time.Time
	invalid := false
	for count := 0; ; count++ {
		raw, ci, err := reader.ReadPacketData()
		if err == io.EOF && ci.CaptureLength > 0 {
			err = io.ErrUnexpectedEOF
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			r.Error(0, err.Error())
			return r
		}
		if count >= 12000 {
			r.Error(0, "packet bound exceeded")
			return r
		}
		if len(raw) < 14 {
			r.Error(0, "truncated Ethernet")
			continue
		}
		kind := binary.BigEndian.Uint16(raw[12:])
		if kind != 0x0800 && kind != 0x86dd {
			r.Error(0, "unsupported Ethernet type")
			continue
		}
		d := ParseIP(raw[14:])
		packets = append(packets, d)
		if ci.Timestamp.After(latest) {
			latest = ci.Timestamp
		}
		for _, e := range d.Errors {
			r.Error(14, e)
		}
		if protocol == "UDP" {
			u := ParseUDP(d, profile == "capture-boundary-hypothesis")
			udps = append(udps, u)
			for _, e := range u.Errors {
				r.Error(14, e)
			}
		}
		// RFC 6946: atomic IPv6 fragments are complete independent datagrams.
		// Their identification must not associate them with a reassembly queue.
		if d.Fragment && (d.Offset != 0 || d.More) && protocol == "IP" {
			key := fmt.Sprintf("%d/%s/%s/%d/%d", d.Version, d.Source, d.Destination, d.Protocol, d.ID)
			if len(groups) >= 256 && groups[key] == nil {
				r.Error(0, "fragment group bound exceeded")
				return r
			}
			groups[key] = append(groups[key], Fragment{Arrival: count + 1, Offset: d.Offset, More: d.More, Bytes: d.Payload, At: ci.Timestamp, Invalid: len(d.Errors) > 0})
		}
	}
	gs := []Group{}
	keys := []string{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := reassemble(key, profile, groups[key], latest)
		gs = append(gs, g)
		if !g.Complete {
			invalid = true
		}
	}
	r.Fields = map[string]any{"Packets": packets, "UDP": udps, "FragmentGroups": gs, "Endpoint": "NOT_MEASURED"}
	normalizedGroups := append([]Group(nil), gs...)
	for i := range normalizedGroups {
		normalizedGroups[i].Policy = ""
	}
	r.Normalized = map[string]any{"Packets": packets, "UDP": udps, "FragmentGroups": normalizedGroups}
	r.Finish(len(input), len(input))
	if len(packets) == 0 || invalid {
		r.Complete = false
	}
	return r
}
