package experiment

import (
	"encoding/binary"
	"golang.org/x/net/idna"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
	"strings"
	"unicode/utf8"
)

func init() { registerAdvanced(53, method53) }

func sniSpecimen(c Config) ([]byte, error) {
	host := []byte("example.test")
	if c.Hostname != "" {
		host = []byte(c.Hostname)
	}
	switch c.Variant {
	case 1:
		host = []byte("xn--bcher-kva.test")
	case 2:
		host = []byte("bücher.test")
	case 3:
		host = []byte{0xff, 0xfe, 'x'}
	case 4:
		host = []byte("example\x00.test")
	case 5:
		host = []byte("x") // length is made zero after serialization
	case 6:
		host = []byte("example.test.")
	}
	h, err := packet.BuildClientHelloSpecimen(host, 0)
	if err != nil {
		return nil, err
	}
	// Shared parser locates extensions; the deterministic serializer has no session ID.
	parsed, err := packet.ParseClientHello(h[4:], 4)
	if err != nil {
		return nil, err
	}
	e := parsed.Extensions[0]
	at := e.Offset
	switch c.Variant {
	case 5:
		binary.BigEndian.PutUint16(h[at+7:], 0)
	case 7: // a padding extension before SNI changes order without changing bytes
		h = append(append(append([]byte(nil), h[:at]...), 0, 21, 0, 0), h[at:]...)
	case 8:
		h = h[:at] // absent extension, consistent enclosing vector
	case 9:
		h = append(h, h[at:at+e.Length]...) // duplicate extension
	case 10:
		h[at+5]++ // list length mismatch
	case 11:
		h[at+3]++ // extension boundary mismatch
	case 12:
		h = h[:len(h)-1]
		return tlsRecords(h, 0, false), nil // preserve truncated enclosing lengths
	case 13: // two distinct host_name entries in a single list
		entry := []byte{0, 0, 10, 'o', 't', 'h', 'e', 'r', '.', 't', 'e', 's', 't'}
		h = append(h, entry...)
		binary.BigEndian.PutUint16(h[at+2:], uint16(e.Length-4+len(entry)))
		binary.BigEndian.PutUint16(h[at+4:], uint16(e.Length-6+len(entry)))
	}
	if c.Variant == 7 || c.Variant == 8 || c.Variant == 9 || c.Variant == 13 {
		n := len(h) - 4
		h[1] = byte(n >> 16)
		h[2] = byte(n >> 8)
		h[3] = byte(n)
		binary.BigEndian.PutUint16(h[at-2:], uint16(len(h)-at))
	}
	return tlsRecords(h, 0, false), nil
}
func method53(c Config) (advancedArtifacts, error) {
	a, _, err := tlsArtifact(Config{}, 0)
	if err != nil {
		return a, err
	}
	a.Input, err = sniSpecimen(c)
	if err != nil {
		return a, err
	}
	a.Observe = func(report differential.Report) any {
		observations := []any{}
		for _, p := range report.Results {
			hs, _ := p.Fields["Handshakes"].([]packet.TLSHandshake)
			for _, h := range hs {
				if h.ClientHello != nil {
					raw := h.ClientHello.RawSNI
					ascii, e := idna.Lookup.ToASCII(string(raw))
					valid := e == nil && utf8.Valid(raw) && len(raw) > 0 && !strings.ContainsAny(string(raw), "\x00 \t\r\n")
					for _, b := range raw {
						if b > 127 {
							valid = false
						}
					}
					observations = append(observations, map[string]any{"Profile": p.Profile, "Raw": raw, "Parsed": h.ClientHello.SNI, "Normalized": ascii, "HostnameValid": valid, "ValidationError": errorText(e), "Extensions": h.ClientHello.Extensions, "Entries": h.ClientHello.ServerNames})
				}
			}
		}
		return map[string]any{"SpecimenID": c.Variant, "HostnameObservations": observations, "Parsers": report.Results}
	}
	return a, nil
}
func errorText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

// Preserve the real client's key shares/random/cipher suites. Only mutate
// name bytes or framing for the same specimen dimension as the offline case.
func mutateLiveSNI(hello []byte, variant int) ([]byte, error) {
	h := append([]byte(nil), hello...)
	parsed, err := packet.ParseClientHello(h[4:], 4)
	if err != nil {
		return nil, err
	}
	for _, e := range parsed.Extensions {
		if e.Type == 0 {
			if variant == 0 {
				return h, nil
			}
			fixture, err := sniSpecimen(Config{Variant: variant})
			if err != nil {
				return nil, err
			}
			// The fixture serializer's extension vector begins at handshake offset
			// 47. Replace only SNI, preserving real key shares and transcript bytes.
			replacement := fixture[5+47:]
			changed := append([]byte(nil), h[:e.Offset]...)
			changed = append(changed, replacement...)
			changed = append(changed, h[e.Offset+e.Length:]...)
			extLengthAt := parsed.Extensions[0].Offset - 2
			binary.BigEndian.PutUint16(changed[extLengthAt:], uint16(len(changed)-extLengthAt-2))
			n := len(changed) - 4
			changed[1] = byte(n >> 16)
			changed[2] = byte(n >> 8)
			changed[3] = byte(n)
			return changed, nil
		}
	}
	return h, nil
}
