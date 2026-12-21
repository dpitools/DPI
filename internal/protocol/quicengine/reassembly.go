package quicengine

import (
	"encoding/hex"
	"fmt"
	"medodpi/internal/packet"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

type ByteRange struct{ Start, End uint64 }
type CryptoStream struct {
	Policy                                                                     string
	Ranges, Missing                                                            []ByteRange
	Bytes, ContiguousBytes, OverlappingBytes, DuplicateBytes, ConflictingBytes int
	Complete                                                                   bool
	OutOfOrderFrames                                                           int
	Hex                                                                        string
}
type Handshake struct {
	Type             uint8
	Offset, Length   int
	Complete         bool
	Fields           []packet.Field
	SNI              []Hostname
	ALPN             []string
	Warnings, Errors []string
	ClientHello      *packet.ClientHello `json:",omitempty"`
}
type Hostname struct {
	Raw, ASCII, Unicode, Classification, Error string
	Valid                                      bool
}

var hostnameProfile = idna.New(idna.MapForLookup(), idna.StrictDomainName(true), idna.ValidateLabels(true), idna.VerifyDNSLength(true), idna.BidiRule())

func NormalizeHostname(raw string) Hostname {
	h := Hostname{Raw: raw, Classification: "Invalid hostname"}
	if !utf8.ValidString(raw) || strings.ContainsAny(raw, "\x00\r\n /:@") {
		h.Error = "invalid hostname characters"
		return h
	}
	ascii, e := hostnameProfile.ToASCII(raw)
	if e != nil {
		h.Error = e.Error()
		return h
	}
	decoded, e := hostnameProfile.ToUnicode(ascii)
	if e != nil {
		h.Error = e.Error()
		return h
	}
	// Round-trip A-label validation rejects malformed Punycode-like strings.
	back, e := hostnameProfile.ToASCII(decoded)
	if e != nil || !strings.EqualFold(back, ascii) {
		h.Error = "IDNA round-trip validation failed"
		return h
	}
	h.Valid = true
	h.ASCII = strings.ToLower(ascii)
	h.Unicode = decoded
	h.Classification = "ASCII DNS hostname"
	if strings.Contains(strings.ToLower(raw), "xn--") {
		h.Classification = "Valid Punycode A-label hostname"
	} else if raw != ascii && !isASCII(raw) {
		h.Classification = "Internationalized hostname normalized with UTS46"
	}
	return h
}
func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}
func reconstruct(frames []Frame, policy string) (CryptoStream, []Handshake, []string) {
	out := CryptoStream{Policy: policy, Ranges: []ByteRange{}, Missing: []ByteRange{}}
	warnings := []string{}
	extent := uint64(0)
	var previousOffset uint64
	seenFrame := false
	for _, f := range frames {
		if f.Type != 6 {
			continue
		}
		if seenFrame && f.DataOffset < previousOffset {
			out.OutOfOrderFrames++
		}
		previousOffset, seenFrame = f.DataOffset, true
		if f.DataOffset > MaxCryptoBytes || uint64(len(f.data)) > MaxCryptoBytes-f.DataOffset {
			warnings = append(warnings, fmt.Sprintf("CRYPTO range at %d exceeds %d-byte analysis bound", f.DataOffset, MaxCryptoBytes))
			continue
		}
		end := f.DataOffset + uint64(len(f.data))
		out.Ranges = append(out.Ranges, ByteRange{f.DataOffset, end})
		if end > extent {
			extent = end
		}
	}
	values := make([]byte, int(extent))
	present := make([]bool, int(extent))
	for _, f := range frames {
		if f.Type != 6 || f.DataOffset > extent || uint64(len(f.data)) > extent-f.DataOffset {
			continue
		}
		for i, b := range f.data {
			at := int(f.DataOffset) + i
			if present[at] {
				out.OverlappingBytes++
				if values[at] == b {
					out.DuplicateBytes++
				} else {
					out.ConflictingBytes++
				}
				if policy == "last-arrival" {
					values[at] = b
				}
			} else {
				present[at] = true
				values[at] = b
				out.Bytes++
			}
		}
	}
	for i := 0; i < len(values); {
		if present[i] {
			i++
			continue
		}
		start := i
		for i < len(values) && !present[i] {
			i++
		}
		out.Missing = append(out.Missing, ByteRange{uint64(start), uint64(i)})
	}
	for out.ContiguousBytes < len(values) && present[out.ContiguousBytes] {
		out.ContiguousBytes++
	}
	out.Complete = extent > 0 && len(out.Missing) == 0 && len(warnings) == 0
	out.Hex = hex.EncodeToString(values[:out.ContiguousBytes])
	messages := parseHandshakes(values[:out.ContiguousBytes])
	if len(out.Missing) > 0 {
		warnings = append(warnings, "CRYPTO gaps prevent reconstruction beyond the first missing byte; missing bytes were not invented")
	}
	return out, messages, warnings
}
func parseHandshakes(b []byte) []Handshake {
	out := []Handshake{}
	for pos := 0; pos < len(b); {
		h := Handshake{Offset: pos, Fields: []packet.Field{}, SNI: []Hostname{}, ALPN: []string{}, Warnings: []string{}}
		if len(b)-pos < 4 {
			h.Warnings = append(h.Warnings, "Incomplete TLS handshake header in CRYPTO stream")
			h.Length = len(b) - pos
			out = append(out, h)
			break
		}
		h.Type = b[pos]
		size := int(b[pos+1])<<16 | int(b[pos+2])<<8 | int(b[pos+3])
		h.Length = size + 4
		if size > MaxCryptoBytes || h.Length > len(b)-pos {
			h.Warnings = append(h.Warnings, "Incomplete or excessive TLS handshake message in CRYPTO stream")
			out = append(out, h)
			break
		}
		h.Complete = true
		// QUIC carries TLS handshake messages without the TLS record layer.
		// Reuse the single shared ClientHello parser and preserve CRYPTO offsets
		// for extension boundaries, while clearing packet-local field offsets.
		if h.Type == 1 {
			hello, e := packet.ParseClientHello(b[pos+4:pos+h.Length], pos+4)
			if e != nil {
				h.Errors = append(h.Errors, e.Error())
			} else {
				h.ClientHello = &hello
				h.Fields = append(h.Fields, hello.Fields...)
				if hello.SNI != "" {
					h.SNI = append(h.SNI, NormalizeHostname(hello.SNI))
				}
				h.ALPN = append(h.ALPN, hello.ALPN...)
			}
		}
		for i := range h.Fields {
			h.Fields[i].Offset = 0
			h.Fields[i].Length = 0
		}
		out = append(out, h)
		pos += h.Length
	}
	return out
}
