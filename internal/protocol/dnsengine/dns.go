// Package dnsengine parses bounded DNS messages and DNS-over-TCP framing.
package dnsengine

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"medodpi/internal/protocol/differential"
	"net"
	"strings"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

const MaxRecords = 2048
const MaxMessages = 64

type Report = differential.Result
type Header struct {
	ID, Flags                                    uint16
	QR, AA, TC, RD, RA, AD, CD                   bool
	Opcode, RCode, Reserved                      uint8
	Questions, Answers, Authorities, Additionals uint16
}
type Question struct {
	Name        string
	Type, Class uint16
	Start, End  int
}
type Pointer struct {
	Offset, Target, Depth int
	Direction             string
}
type Record struct {
	Section, Name string
	Type, Class   uint16
	TTL           uint32
	Start, End    int
	RDataHex      string
	Parsed        map[string]any
}
type Message struct {
	Start, End               int
	Header                   Header
	Questions                []Question
	Records                  []Record
	Pointers                 []Pointer
	MaxPointerDepth          int
	PointerMetadataTruncated bool
}
type Adapter struct{ Profile, Transport string }

func (a Adapter) Name() string     { return a.Profile }
func (a Adapter) Protocol() string { return "DNS" }
func (a Adapter) Version() string  { return "1" }
func (a Adapter) Parse(ctx context.Context, b []byte) (Report, error) {
	if e := ctx.Err(); e != nil {
		return Report{}, e
	}
	return Analyze(b, a.Profile, a.Transport), nil
}
func Profiles() []differential.Profile {
	return []differential.Profile{
		{ID: "strict", Name: "Bounded standards-oriented DNS", Implementation: "MedoDPI native DNS parser", Version: "1", Standards: "RFC 1035/6891 structure; backward pointers; reserved Z bit rejected", Framing: "UDP message or TCP length prefix; exact record counts", HostRule: "DNS label decoding with 32-pointer maximum", Protocols: []string{"DNS/UDP", "DNS/TCP"}, Limitations: "Parser resource limit can reject unusually deep but otherwise decodable chains; no resolver response inferred"},
		{ID: "reference", Name: "gopacket DNS reference", Implementation: "github.com/google/gopacket/layers.DNS", Version: "1.1.19", Standards: "Actual library parser behavior with bounded message and record preflight", Framing: "Shared TCP/UDP envelope; independent DNS record parser", HostRule: "gopacket recursive compressed-name decoding (255 recursion maximum)", Protocols: []string{"DNS/UDP", "DNS/TCP"}, Limitations: "Acceptance is a library observation, not a resolver measurement"},
		{ID: "experimental", Name: "Permissive DNS comparison model", Implementation: "MedoDPI configurable model", Version: "1", Standards: "Forward pointers and reserved Z flag tolerated; loop and bounds checks retained", Framing: "UDP message or TCP length prefix; exact record counts", HostRule: "128-pointer maximum", Experimental: true, Protocols: []string{"DNS/UDP", "DNS/TCP"}, Limitations: "Named experimental parser policy; no specific censor equivalence"},
	}
}
func Analyze(input []byte, profile, transport string) Report {
	if profile == "" {
		profile = "strict"
	}
	if transport == "" {
		transport = "udp"
	}
	transport = strings.ToLower(transport)
	r := differential.NewResult("DNS", profile, "MedoDPI bounded DNS parser", len(input))
	if len(input) > differential.MaxInput {
		r.Error(0, "DNS input exceeds 1 MiB")
		return r
	}
	known := false
	for _, p := range Profiles() {
		if p.ID == profile {
			known = true
			r.Implementation = p.Implementation
			r.Version = p.Version
		}
	}
	if !known {
		r.Error(0, "unknown DNS parser profile")
		return r
	}
	if transport != "udp" && transport != "tcp" {
		r.Error(0, "DNS transport must be udp or tcp")
		return r
	}
	messages := []Message{}
	pos := 0
	for pos < len(input) && len(messages) < MaxMessages {
		start := pos
		payload := input[pos:]
		envelope := 0
		if transport == "tcp" {
			if len(payload) < 2 {
				r.Error(pos, "incomplete DNS-over-TCP length prefix")
				break
			}
			n := int(binary.BigEndian.Uint16(payload))
			if n < 12 || n > len(payload)-2 {
				r.Error(pos, "invalid or incomplete DNS-over-TCP message length")
				break
			}
			envelope = 2
			payload = payload[2 : 2+n]
		}
		if len(payload) > 65535 {
			r.Error(pos, "DNS message exceeds 65535 bytes")
			break
		}
		var m Message
		var consumed int
		var err error
		if profile == "reference" {
			m, consumed, err = reference(payload)
		} else {
			m, consumed, err = parseMessage(payload, profile)
		}
		shiftMessage(&m, start+envelope)
		m.Start = start
		m.End = start + envelope + consumed
		messages = append(messages, m)
		if err != nil {
			r.Error(start+envelope+consumed, err.Error())
			break
		}
		if consumed != len(payload) {
			r.Error(start+envelope+consumed, "bytes remain after advertised DNS records")
			break
		}
		pos = start + envelope + len(payload)
		r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: "DNS message", Start: start, End: pos})
		if m.Header.TC {
			r.Warnings = append(r.Warnings, "DNS truncation flag is set; a complete DNS header/body is not proof of a complete answer")
		}
		if m.PointerMetadataTruncated {
			r.Warnings = append(r.Warnings, "Pointer reference metadata capped at 4096 entries")
		}
		if transport == "udp" {
			break
		}
	}
	if len(messages) == MaxMessages && pos < len(input) {
		r.Error(pos, "DNS TCP message count exceeds bound")
	}
	if len(input) == 0 {
		r.Error(0, "empty DNS input")
	}
	r.Fields["Transport"] = transport
	r.Fields["Messages"] = messages
	r.Normalized = normalized(messages)
	r.Finish(pos, len(input))
	return r
}
func header(b []byte) (Header, error) {
	h := Header{}
	if len(b) < 12 {
		return h, fmt.Errorf("DNS header is incomplete")
	}
	h.ID = binary.BigEndian.Uint16(b)
	h.Flags = binary.BigEndian.Uint16(b[2:])
	h.Questions = binary.BigEndian.Uint16(b[4:])
	h.Answers = binary.BigEndian.Uint16(b[6:])
	h.Authorities = binary.BigEndian.Uint16(b[8:])
	h.Additionals = binary.BigEndian.Uint16(b[10:])
	h.QR = h.Flags&0x8000 != 0
	h.Opcode = uint8(h.Flags>>11) & 15
	h.AA = h.Flags&0x0400 != 0
	h.TC = h.Flags&0x0200 != 0
	h.RD = h.Flags&0x0100 != 0
	h.RA = h.Flags&0x80 != 0
	h.Reserved = uint8(h.Flags>>6) & 1
	h.AD = h.Flags&0x20 != 0
	h.CD = h.Flags&0x10 != 0
	h.RCode = uint8(h.Flags) & 15
	total := uint32(h.Questions) + uint32(h.Answers) + uint32(h.Authorities) + uint32(h.Additionals)
	if total > MaxRecords {
		return h, fmt.Errorf("DNS record count exceeds %d", MaxRecords)
	}
	return h, nil
}

type parser struct {
	data   []byte
	strict bool
	limit  int
	m      *Message
}

func parseMessage(b []byte, profile string) (Message, int, error) {
	m := Message{Questions: []Question{}, Records: []Record{}, Pointers: []Pointer{}}
	h, e := header(b)
	m.Header = h
	if e != nil {
		return m, 0, e
	}
	if profile == "strict" && h.Reserved != 0 {
		return m, 2, fmt.Errorf("reserved DNS Z flag is set")
	}
	p := parser{data: b, strict: profile == "strict", limit: 128, m: &m}
	if p.strict {
		p.limit = 32
	}
	pos := 12
	for i := 0; i < int(h.Questions); i++ {
		start := pos
		name, end, e := p.name(pos)
		if e != nil {
			return m, pos, e
		}
		pos = end
		if len(b)-pos < 4 {
			return m, pos, fmt.Errorf("incomplete DNS question fields")
		}
		q := Question{Name: name, Type: binary.BigEndian.Uint16(b[pos:]), Class: binary.BigEndian.Uint16(b[pos+2:]), Start: start, End: pos + 4}
		m.Questions = append(m.Questions, q)
		pos += 4
	}
	for _, section := range []struct {
		name  string
		count uint16
	}{{"answer", h.Answers}, {"authority", h.Authorities}, {"additional", h.Additionals}} {
		for i := 0; i < int(section.count); i++ {
			start := pos
			name, end, e := p.name(pos)
			if e != nil {
				return m, pos, e
			}
			pos = end
			if len(b)-pos < 10 {
				return m, pos, fmt.Errorf("incomplete DNS resource-record header")
			}
			typ, class := binary.BigEndian.Uint16(b[pos:]), binary.BigEndian.Uint16(b[pos+2:])
			ttl := binary.BigEndian.Uint32(b[pos+4:])
			size := int(binary.BigEndian.Uint16(b[pos+8:]))
			pos += 10
			if size > len(b)-pos {
				return m, pos, fmt.Errorf("DNS RDLENGTH exceeds available message")
			}
			rec := Record{Section: section.name, Name: name, Type: typ, Class: class, TTL: ttl, Start: start, End: pos + size, RDataHex: hex.EncodeToString(b[pos : pos+size]), Parsed: map[string]any{}}
			if e = p.rdata(&rec, pos, pos+size); e != nil {
				return m, pos, e
			}
			m.Records = append(m.Records, rec)
			pos += size
		}
	}
	m.End = pos
	return m, pos, nil
}
func (p *parser) name(start int) (string, int, error) {
	if start < 0 || start >= len(p.data) {
		return "", start, fmt.Errorf("DNS name starts outside message")
	}
	pos, end := start, -1
	visited := map[int]bool{}
	labels := []string{}
	wire := 1
	depth := 0
	for steps := 0; steps < 512; steps++ {
		if pos >= len(p.data) {
			return "", start, fmt.Errorf("DNS name is truncated")
		}
		if visited[pos] {
			return "", start, fmt.Errorf("DNS compression-pointer loop")
		}
		visited[pos] = true
		c := p.data[pos]
		if c == 0 {
			if end < 0 {
				end = pos + 1
			}
			return strings.Join(labels, "."), end, nil
		}
		switch c & 0xc0 {
		case 0xc0:
			if len(p.data)-pos < 2 {
				return "", start, fmt.Errorf("DNS compression pointer is truncated")
			}
			target := int(c&0x3f)<<8 | int(p.data[pos+1])
			depth++
			direction := "backward"
			if target > pos {
				direction = "forward"
			} else if target == pos {
				direction = "self"
			}
			if len(p.m.Pointers) < 4096 {
				p.m.Pointers = append(p.m.Pointers, Pointer{Offset: pos, Target: target, Depth: depth, Direction: direction})
			} else {
				p.m.PointerMetadataTruncated = true
			}
			p.m.MaxPointerDepth = max(p.m.MaxPointerDepth, depth)
			if depth > p.limit {
				return "", start, fmt.Errorf("DNS pointer depth exceeds %d", p.limit)
			}
			if target >= len(p.data) {
				return "", start, fmt.Errorf("DNS pointer target outside message")
			}
			if p.strict && (target < 12 || target >= pos) {
				return "", start, fmt.Errorf("DNS pointer must refer to an earlier name occurrence")
			}
			if end < 0 {
				end = pos + 2
			}
			pos = target
		case 0:
			n := int(c)
			if n > 63 || n > len(p.data)-pos-1 {
				return "", start, fmt.Errorf("invalid or truncated DNS label")
			}
			wire += n + 1
			if wire > 255 {
				return "", start, fmt.Errorf("expanded DNS name exceeds 255 octets")
			}
			labels = append(labels, escapedLabel(p.data[pos+1:pos+1+n]))
			pos += n + 1
		default:
			return "", start, fmt.Errorf("unsupported DNS label encoding")
		}
	}
	return "", start, fmt.Errorf("DNS name operation bound exceeded")
}
func escapedLabel(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		if c >= 33 && c <= 126 && c != '.' && c != '\\' {
			s.WriteByte(c)
		} else {
			fmt.Fprintf(&s, "\\%03d", c)
		}
	}
	return s.String()
}
func (p *parser) rdata(r *Record, start, end int) error {
	b := p.data[start:end]
	switch r.Type {
	case 1:
		if len(b) != 4 {
			return fmt.Errorf("A RDATA must contain four octets")
		}
		r.Parsed["Address"] = net.IP(b).String()
	case 28:
		if len(b) != 16 {
			return fmt.Errorf("AAAA RDATA must contain sixteen octets")
		}
		r.Parsed["Address"] = net.IP(b).String()
	case 2, 5, 12:
		name, next, e := p.name(start)
		if e != nil {
			return e
		}
		if next != end {
			return fmt.Errorf("name RDATA length mismatch")
		}
		r.Parsed["Name"] = name
	case 15:
		if len(b) < 3 {
			return fmt.Errorf("MX RDATA is truncated")
		}
		name, next, e := p.name(start + 2)
		if e != nil {
			return e
		}
		if next != end {
			return fmt.Errorf("MX RDATA length mismatch")
		}
		r.Parsed["Preference"] = binary.BigEndian.Uint16(b)
		r.Parsed["Exchange"] = name
	case 6:
		name, next, e := p.name(start)
		if e != nil {
			return e
		}
		mailbox, after, e := p.name(next)
		if e != nil {
			return e
		}
		if end-after != 20 {
			return fmt.Errorf("SOA RDATA length mismatch")
		}
		r.Parsed["MName"] = name
		r.Parsed["RName"] = mailbox
		for i, k := range []string{"Serial", "Refresh", "Retry", "Expire", "Minimum"} {
			r.Parsed[k] = binary.BigEndian.Uint32(p.data[after+i*4:])
		}
	case 16:
		texts := []string{}
		for pos := 0; pos < len(b); {
			n := int(b[pos])
			pos++
			if n > len(b)-pos {
				return fmt.Errorf("TXT character string is truncated")
			}
			texts = append(texts, string(b[pos:pos+n]))
			pos += n
		}
		r.Parsed["Text"] = texts
	case 41:
		if r.Name != "" || r.Section != "additional" {
			return fmt.Errorf("EDNS OPT must use root owner in additional section")
		}
		r.Parsed["UDPSize"] = r.Class
		r.Parsed["ExtendedRCode"] = r.TTL >> 24
		r.Parsed["Version"] = (r.TTL >> 16) & 255
		r.Parsed["DNSSECOK"] = r.TTL&0x8000 != 0
		options := []map[string]any{}
		for pos := 0; pos < len(b); {
			if len(b)-pos < 4 {
				return fmt.Errorf("EDNS option header is truncated")
			}
			code, n := binary.BigEndian.Uint16(b[pos:]), int(binary.BigEndian.Uint16(b[pos+2:]))
			pos += 4
			if n > len(b)-pos {
				return fmt.Errorf("EDNS option length exceeds RDATA")
			}
			options = append(options, map[string]any{"Code": code, "DataHex": hex.EncodeToString(b[pos : pos+n])})
			pos += n
		}
		r.Parsed["Options"] = options
	}
	return nil
}
func shiftMessage(m *Message, n int) {
	for i := range m.Questions {
		m.Questions[i].Start += n
		m.Questions[i].End += n
	}
	for i := range m.Records {
		m.Records[i].Start += n
		m.Records[i].End += n
	}
	for i := range m.Pointers {
		m.Pointers[i].Offset += n
		m.Pointers[i].Target += n
	}
}
func reference(b []byte) (result Message, consumed int, err error) {
	defer func() {
		if recover() != nil {
			result = Message{Questions: []Question{}, Records: []Record{}, Pointers: []Pointer{}}
			consumed = 0
			err = fmt.Errorf("reference DNS parser rejected malformed input; third-party decoder failure contained")
		}
	}()
	m := Message{Questions: []Question{}, Records: []Record{}, Pointers: []Pointer{}}
	h, e := header(b)
	m.Header = h
	if e != nil {
		return m, 0, e
	}
	extent, e := referenceExtent(b, h)
	if e != nil {
		return m, extent, e
	}
	var d layers.DNS
	if e = d.DecodeFromBytes(b, gopacket.NilDecodeFeedback); e != nil {
		return m, 0, e
	}
	for _, q := range d.Questions {
		m.Questions = append(m.Questions, Question{Name: string(q.Name), Type: uint16(q.Type), Class: uint16(q.Class), Start: -1, End: -1})
	}
	for _, section := range []struct {
		name    string
		records []layers.DNSResourceRecord
	}{{"answer", d.Answers}, {"authority", d.Authorities}, {"additional", d.Additionals}} {
		for _, v := range section.records {
			r := Record{Section: section.name, Name: string(v.Name), Type: uint16(v.Type), Class: uint16(v.Class), TTL: v.TTL, Start: -1, End: -1, RDataHex: hex.EncodeToString(v.Data), Parsed: map[string]any{}}
			switch v.Type {
			case layers.DNSTypeA, layers.DNSTypeAAAA:
				r.Parsed["Address"] = v.IP.String()
			case layers.DNSTypeNS:
				r.Parsed["Name"] = string(v.NS)
			case layers.DNSTypeCNAME:
				r.Parsed["Name"] = string(v.CNAME)
			case layers.DNSTypePTR:
				r.Parsed["Name"] = string(v.PTR)
			case layers.DNSTypeMX:
				r.Parsed["Preference"] = v.MX.Preference
				r.Parsed["Exchange"] = string(v.MX.Name)
			case layers.DNSTypeTXT:
				texts := []string{}
				for _, t := range v.TXTs {
					texts = append(texts, string(t))
				}
				r.Parsed["Text"] = texts
			case layers.DNSTypeSOA:
				r.Parsed["MName"] = string(v.SOA.MName)
				r.Parsed["RName"] = string(v.SOA.RName)
				r.Parsed["Serial"] = v.SOA.Serial
				r.Parsed["Refresh"] = v.SOA.Refresh
				r.Parsed["Retry"] = v.SOA.Retry
				r.Parsed["Expire"] = v.SOA.Expire
				r.Parsed["Minimum"] = v.SOA.Minimum
			case layers.DNSTypeOPT:
				r.Parsed["UDPSize"] = r.Class
				r.Parsed["ExtendedRCode"] = r.TTL >> 24
				r.Parsed["Version"] = (r.TTL >> 16) & 255
				r.Parsed["DNSSECOK"] = r.TTL&0x8000 != 0
				options := []map[string]any{}
				for _, o := range v.OPT {
					options = append(options, map[string]any{"Code": uint16(o.Code), "DataHex": hex.EncodeToString(o.Data)})
				}
				r.Parsed["Options"] = options
			}
			m.Records = append(m.Records, r)
		}
	}
	// Independent framing walk provides the exact consumed extent without using
	// native semantic validation. gopacket does not expose a trailing-byte cursor.
	m.End = extent
	return m, extent, nil
}
func referenceExtent(b []byte, h Header) (int, error) {
	skipName := func(pos int) (int, error) {
		for steps := 0; steps < 256; steps++ {
			if pos >= len(b) {
				return pos, fmt.Errorf("truncated DNS name")
			}
			n := int(b[pos])
			if n&0xc0 == 0xc0 {
				if pos+2 > len(b) {
					return pos, fmt.Errorf("truncated pointer")
				}
				return pos + 2, nil
			}
			if n&0xc0 != 0 {
				return pos, fmt.Errorf("invalid label")
			}
			pos++
			if n == 0 {
				return pos, nil
			}
			if n > len(b)-pos {
				return pos, fmt.Errorf("truncated label")
			}
			pos += n
		}
		return pos, fmt.Errorf("DNS label bound exceeded")
	}
	pos := 12
	for i := 0; i < int(h.Questions); i++ {
		var e error
		pos, e = skipName(pos)
		if e != nil {
			return pos, e
		}
		if len(b)-pos < 4 {
			return pos, fmt.Errorf("truncated question")
		}
		pos += 4
	}
	total := int(h.Answers) + int(h.Authorities) + int(h.Additionals)
	for i := 0; i < total; i++ {
		var e error
		pos, e = skipName(pos)
		if e != nil {
			return pos, e
		}
		if len(b)-pos < 10 {
			return pos, fmt.Errorf("truncated record")
		}
		n := int(binary.BigEndian.Uint16(b[pos+8:]))
		pos += 10
		if n > len(b)-pos {
			return pos, fmt.Errorf("truncated RDATA")
		}
		pos += n
	}
	return pos, nil
}
func normalized(messages []Message) any {
	out := make([]any, 0, len(messages))
	for _, m := range messages {
		questions := []any{}
		for _, q := range m.Questions {
			questions = append(questions, map[string]any{"Name": q.Name, "Type": q.Type, "Class": q.Class})
		}
		records := []any{}
		for _, r := range m.Records {
			records = append(records, map[string]any{"Section": r.Section, "Name": r.Name, "Type": r.Type, "Class": r.Class, "TTL": r.TTL, "RDataHex": r.RDataHex, "Parsed": r.Parsed})
		}
		out = append(out, map[string]any{"Start": m.Start, "End": m.End, "Header": m.Header, "Questions": questions, "Records": records})
	}
	return map[string]any{"Messages": out}
}
