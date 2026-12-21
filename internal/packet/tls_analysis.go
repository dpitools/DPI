package packet

import (
	"encoding/binary"
	"fmt"
)

type TLSExtension struct {
	Type           uint16
	Offset, Length int
	Name           string
}
type ClientHello struct {
	RawSNI            []byte
	ServerNames       []ServerName
	LegacyVersion     uint16
	SessionIDLength   int
	CipherSuites      []uint16
	SNI               string
	ALPN              []string
	SupportedVersions []uint16
	Extensions        []TLSExtension
	PaddingLength     int
	Fields            []Field
}
type ServerName struct {
	Type           uint8
	Offset, Length int
	Bytes          []byte
}
type TLSRecord struct {
	Offset, Length, ContentLength int
	Type                          uint8
	Version                       uint16
	Complete                      bool
}
type TLSHandshake struct {
	Type                  uint8
	Length, LogicalOffset int
	RecordIndices         []int
	PacketOffset          *int
	ClientHello           *ClientHello `json:",omitempty"`
	Fields                []Field
}
type TLSReport struct {
	Records          []TLSRecord
	Handshakes       []TLSHandshake
	Errors, Warnings []string
	Complete         bool
}

// ParseClientHello parses a handshake body. base locates its original bytes;
// callers reconstructing streams clear packet-local offsets in their presentation.
func ParseClientHello(b []byte, base int) (ClientHello, error) {
	out := ClientHello{CipherSuites: []uint16{}, ALPN: []string{}, SupportedVersions: []uint16{}, Extensions: []TLSExtension{}, Fields: []Field{}}
	fail := func(message string) (ClientHello, error) { return out, fmt.Errorf("ClientHello: %s", message) }
	if len(b) < 35 {
		return fail("truncated version, random or session ID")
	}
	out.LegacyVersion = binary.BigEndian.Uint16(b)
	pos := 34
	n := int(b[pos])
	pos++
	if n > 32 || n > len(b)-pos {
		return fail("invalid session ID length")
	}
	out.SessionIDLength = n
	out.Fields = append(out.Fields, F("Session ID length", n, base+34, 1))
	pos += n
	if len(b)-pos < 2 {
		return fail("missing cipher suites")
	}
	n = int(binary.BigEndian.Uint16(b[pos:]))
	pos += 2
	if n < 2 || n%2 != 0 || n > len(b)-pos {
		return fail("invalid cipher suite vector")
	}
	for i := 0; i < n; i += 2 {
		v := binary.BigEndian.Uint16(b[pos+i:])
		out.CipherSuites = append(out.CipherSuites, v)
		out.Fields = append(out.Fields, F("Cipher suite", fmt.Sprintf("0x%04x", v), base+pos+i, 2))
	}
	pos += n
	if pos >= len(b) {
		return fail("missing compression methods")
	}
	n = int(b[pos])
	pos++
	if n < 1 || n > len(b)-pos {
		return fail("invalid compression vector")
	}
	pos += n
	if pos == len(b) {
		return out, nil
	}
	if len(b)-pos < 2 {
		return fail("missing extensions length")
	}
	n = int(binary.BigEndian.Uint16(b[pos:]))
	pos += 2
	if n != len(b)-pos {
		return fail("extensions length disagrees with handshake")
	}
	seen := map[uint16]bool{}
	for pos < len(b) {
		if len(b)-pos < 4 {
			return fail("truncated extension header")
		}
		kind := binary.BigEndian.Uint16(b[pos:])
		size := int(binary.BigEndian.Uint16(b[pos+2:]))
		start := pos + 4
		if size > len(b)-start {
			return fail("extension exceeds handshake")
		}
		if seen[kind] {
			return fail("duplicate extension")
		}
		seen[kind] = true
		e := b[start : start+size]
		name := fmt.Sprintf("type %d", kind)
		out.Fields = append(out.Fields, F("Extension", fmt.Sprintf("type=%d length=%d", kind, size), base+pos, 4+size))
		switch kind {
		case 0:
			name = "server_name"
			out.Extensions = append(out.Extensions, TLSExtension{kind, base + pos, 4 + size, name})
			if len(e) < 3 || int(binary.BigEndian.Uint16(e)) != len(e)-2 {
				return fail("invalid server-name list length")
			}
			for j := 2; j < len(e); {
				if len(e)-j < 3 {
					return fail("truncated server-name entry")
				}
				length := int(binary.BigEndian.Uint16(e[j+1:]))
				at := j + 3
				out.ServerNames = append(out.ServerNames, ServerName{Type: e[j], Offset: base + start + at, Length: length, Bytes: append([]byte(nil), e[at:min(at+length, len(e))]...)})
				if length == 0 || length > len(e)-at {
					return fail("invalid server-name entry length")
				}
				if e[j] == 0 {
					if out.SNI != "" {
						return fail("duplicate host_name")
					}
					out.SNI = string(e[at : at+length])
					out.RawSNI = append([]byte(nil), e[at:at+length]...)
					out.Fields = append(out.Fields, F("Visible SNI", out.SNI, base+start+at, length))
				}
				j = at + length
			}
		case 16:
			name = "application_layer_protocol_negotiation"
			if len(e) < 4 || int(binary.BigEndian.Uint16(e)) != len(e)-2 {
				return fail("invalid ALPN list length")
			}
			for j := 2; j < len(e); {
				length := int(e[j])
				j++
				if length == 0 || length > len(e)-j {
					return fail("invalid ALPN entry")
				}
				value := string(e[j : j+length])
				out.ALPN = append(out.ALPN, value)
				out.Fields = append(out.Fields, F("ALPN", value, base+start+j, length))
				j += length
			}
		case 43:
			name = "supported_versions"
			if len(e) < 3 || int(e[0]) != len(e)-1 || e[0]%2 != 0 {
				return fail("invalid supported-version vector")
			}
			for j := 1; j < len(e); j += 2 {
				v := binary.BigEndian.Uint16(e[j:])
				out.SupportedVersions = append(out.SupportedVersions, v)
				out.Fields = append(out.Fields, F("Supported version", fmt.Sprintf("0x%04x", v), base+start+j, 2))
			}
		case 21:
			name = "padding"
			out.PaddingLength = len(e)
			for _, v := range e {
				if v != 0 {
					return fail("nonzero padding byte")
				}
			}
		case 0xfe0d:
			name = "encrypted_client_hello"
			out.Fields = append(out.Fields, F("ECH", "Encrypted ClientHello present; inner hostname unavailable", base+start, size))
		}
		if kind != 0 {
			out.Extensions = append(out.Extensions, TLSExtension{kind, base + pos, 4 + size, name})
		}
		pos = start + size
	}
	return out, nil
}

// AnalyzeTLS is the common bounded record and handshake engine used by packet,
// reconstructed-stream and experiment views. It never asserts session completion.
func AnalyzeTLS(b []byte, base int) TLSReport {
	out := TLSReport{Records: []TLSRecord{}, Handshakes: []TLSHandshake{}, Errors: []string{}, Warnings: []string{}, Complete: true}
	if len(b) == 0 {
		out.Complete = false
		out.Warnings = append(out.Warnings, "No TLS record bytes available")
		return out
	}
	var pending []byte
	var locations, recordIDs []int
	logical := 0
	for pos := 0; pos < len(b); {
		if len(b)-pos < 5 {
			out.Warnings = append(out.Warnings, "Incomplete TLS record header; TCP reassembly required")
			out.Complete = false
			break
		}
		typ := b[pos]
		version := binary.BigEndian.Uint16(b[pos+1:])
		n := int(binary.BigEndian.Uint16(b[pos+3:]))
		end := pos + 5 + n
		if typ < 20 || typ > 23 || version < 0x0300 || version > 0x0304 {
			out.Errors = append(out.Errors, "Invalid TLS record type or version")
			out.Complete = false
			break
		}
		if n > 18432 {
			out.Errors = append(out.Errors, "TLS record exceeds supported length bound")
			out.Complete = false
			break
		}
		index := len(out.Records)
		out.Records = append(out.Records, TLSRecord{base + pos, n + 5, n, typ, version, end <= len(b)})
		if end > len(b) {
			out.Warnings = append(out.Warnings, "TLS record continues in subsequent TCP bytes")
			out.Complete = false
			break
		}
		if typ == 22 {
			if n == 0 {
				out.Errors = append(out.Errors, "Empty TLS handshake record")
			}
			if len(pending)+n > 1024*1024 {
				out.Errors = append(out.Errors, "Handshake exceeds analysis bound")
				out.Complete = false
				break
			}
			pending = append(pending, b[pos+5:end]...)
			for i := pos + 5; i < end; i++ {
				locations = append(locations, base+i)
				recordIDs = append(recordIDs, index)
			}
			for len(pending) >= 4 {
				size := int(pending[1])<<16 | int(pending[2])<<8 | int(pending[3])
				if size > 1024*1024 {
					out.Errors = append(out.Errors, "Handshake exceeds analysis bound")
					out.Complete = false
					return out
				}
				if size+4 > len(pending) {
					break
				}
				h := TLSHandshake{Type: pending[0], Length: size + 4, LogicalOffset: logical, RecordIndices: []int{}, Fields: []Field{}}
				contiguous := true
				lastRecord := -1
				for i := 0; i < size+4; i++ {
					if recordIDs[i] != lastRecord {
						h.RecordIndices = append(h.RecordIndices, recordIDs[i])
						lastRecord = recordIDs[i]
					}
					if locations[i] != locations[0]+i {
						contiguous = false
					}
				}
				h.Fields = append(h.Fields, F("Handshake type", h.Type, locations[0], 1))
				if contiguous {
					x := locations[0]
					h.PacketOffset = &x
				}
				if h.Type == 1 {
					hello, e := ParseClientHello(pending[4:4+size], locations[0]+4)
					h.ClientHello = &hello // retain partial metadata and raw SNI on structural rejection
					if e != nil {
						out.Errors = append(out.Errors, e.Error())
					} else {
						h.ClientHello = &hello
						h.Fields = append(h.Fields, hello.Fields...)
					}
				} else if h.Type == 2 {
					if size < 38 {
						out.Errors = append(out.Errors, "Truncated ServerHello")
					} else {
						h.Fields = append(h.Fields, F("ServerHello legacy version", fmt.Sprintf("0x%04x", binary.BigEndian.Uint16(pending[4:])), locations[0]+4, 2))
					}
				} else if h.Type != 0 && h.Type != 4 && h.Type != 8 && h.Type != 11 && h.Type != 12 && h.Type != 13 && h.Type != 14 && h.Type != 15 && h.Type != 16 && h.Type != 20 && h.Type != 24 {
					out.Errors = append(out.Errors, "Unsupported TLS handshake type")
				}
				if !contiguous {
					for i := range h.Fields {
						h.Fields[i].Offset = 0
						h.Fields[i].Length = 0
					}
					if h.ClientHello != nil {
						for i := range h.ClientHello.Fields {
							h.ClientHello.Fields[i].Offset = 0
							h.ClientHello.Fields[i].Length = 0
						}
					}
				}
				out.Handshakes = append(out.Handshakes, h)
				logical += 4 + size
				pending = pending[4+size:]
				locations = locations[4+size:]
				recordIDs = recordIDs[4+size:]
			}
		} else if len(pending) > 0 {
			out.Errors = append(out.Errors, "Non-handshake record interrupts incomplete plaintext handshake")
			pending = nil
			locations = nil
			recordIDs = nil
			out.Complete = false
		}
		pos = end
	}
	if len(pending) > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("%d incomplete handshake bytes buffered", len(pending)))
		out.Complete = false
	}
	if len(out.Errors) > 0 {
		out.Complete = false
	}
	return out
}
