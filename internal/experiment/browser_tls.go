package experiment

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"medodpi/internal/packet"
	"strings"
)

func BrowserInputHash(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

type BrowserConfig struct {
	Browser, URL, Mode, Proxy, Provider, VPNSession, Interface, CertificateSPKI string
	OutboundInterface                                                           string `json:",omitempty"`
	DOHURL                                                                      string `json:",omitempty"`
	DecoySNI                                                                    string
	ExpectedVPNPeer                                                             string
	Authorized, Headless                                                        bool
	Baseline                                                                    bool
	ObservationOnly                                                             bool `json:",omitempty"`
	Listen                                                                      string
}

type BrowserTLSPlan struct {
	Method, Variant                 int
	OriginalSHA256, CandidateSHA256 string
	Original, Candidate             []byte
	RecordLengths                   []int
	Boundary                        int
	Validated                       bool
	Diagnostic                      bool
	HandshakeTranscriptPreserved    bool
	Detail                          string
}

// ReplaceBrowserClientHelloSNI changes only the hostname bytes. Requiring an
// equal length keeps every TLS vector length intact. The changed handshake
// transcript is suitable only for a decoy which is rejected before delivery.
func ReplaceBrowserClientHelloSNI(record []byte, decoy string) ([]byte, error) {
	if len(record) < 9 || record[0] != 22 || record[5] != 1 || int(binary.BigEndian.Uint16(record[3:5])) != len(record)-5 {
		return nil, fmt.Errorf("need one complete ClientHello record")
	}
	if !validDecoyHostname(decoy) {
		return nil, fmt.Errorf("decoy SNI must be a plain DNS hostname")
	}
	handshake := record[5:]
	if len(handshake) < 4 || handshake[0] != 1 || int(handshake[1])<<16|int(handshake[2])<<8|int(handshake[3]) != len(handshake)-4 {
		return nil, fmt.Errorf("incomplete ClientHello")
	}
	parsed, err := packet.ParseClientHello(handshake[4:], 0)
	if err != nil {
		return nil, err
	}
	field := -1
	for _, f := range parsed.Fields {
		if f.Name == "Visible SNI" {
			field = f.Offset
			break
		}
	}
	if field < 0 {
		return nil, fmt.Errorf("ClientHello has no visible SNI")
	}
	if len(decoy) != len(parsed.RawSNI) {
		return nil, fmt.Errorf("decoy SNI must be %d bytes to preserve TLS lengths", len(parsed.RawSNI))
	}
	out := append([]byte(nil), record...)
	copy(out[9+field:], decoy)
	if strings.EqualFold(string(parsed.RawSNI), decoy) {
		return nil, fmt.Errorf("decoy SNI must differ from the requested hostname")
	}
	return out, nil
}

// BrowserRawDecoySegment bounds a decoy ClientHello payload to fit within a
// single IPv4 MTU TCP segment (for example when Firefox sends a ~1893-byte
// post-quantum ML-KEM ClientHello on a 1500-byte Ethernet/Wi-Fi MTU). Keeping
// the prefix through the replaced SNI preserves a valid decoy prefix for DPI
// without triggering Linux EMSGSIZE or IP fragmentation on raw sockets.
func BrowserRawDecoySegment(decoy []byte, maxPayload int) []byte {
	if maxPayload <= 0 || len(decoy) <= maxPayload {
		return append([]byte(nil), decoy...)
	}
	if len(decoy) > 9 && decoy[0] == 22 && decoy[5] == 1 {
		if parsed, err := packet.ParseClientHello(decoy[9:], 0); err == nil {
			for _, field := range parsed.Fields {
				if field.Name == "Visible SNI" {
					sniEnd := 9 + field.Offset + field.Length
					if sniEnd > maxPayload && len(parsed.RawSNI) > 0 {
						if compact, buildErr := packet.BuildClientHello(string(parsed.RawSNI), 0); buildErr == nil {
							compactRec := append([]byte{22, decoy[1], decoy[2], byte(len(compact) >> 8), byte(len(compact))}, compact...)
							if len(compactRec) <= maxPayload {
								return compactRec
							}
						}
					}
					break
				}
			}
		}
	}
	return append([]byte(nil), decoy[:maxPayload]...)
}

func validDecoyHostname(host string) bool {
	if len(host) < 1 || len(host) > 253 || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// These browser adapters measure unchanged traffic. They never run the
// corresponding offline strategy selector or server-side packet fixture.
func BrowserObservationMethod(id int) bool { return id == 12 || id == 13 }

func BrowserMethodRequirements(c Config) []string {
	observation := c.Browser != nil && c.Browser.ObservationOnly
	if BrowserObservationMethod(c.Method) {
		if !observation || c.Variant != 0 || c.Browser.Baseline || len(c.Chain) != 0 {
			return []string{"methods 12 and 13 require an explicit observation-only browser session without a chain or baseline"}
		}
		return nil
	}
	if observation {
		return []string{"observation-only browser sessions support methods 12 and 13"}
	}
	if BrowserQUICMethod(c.Method) {
		return BrowserQUICMethodRequirements(c)
	}
	if missing, handled := BrowserTCPMethodRequirements(c); handled {
		return missing
	}
	if BrowserHTTPMethod(c.Method) {
		return BrowserHTTPMethodRequirements(c)
	}
	if missing, handled := BrowserExtendedTLSRequirements(c); handled {
		return missing
	}
	switch c.Method {
	case 1:
		if c.Variant >= 0 && c.Variant <= 3 {
			return nil
		}
	case 2:
		if c.Variant >= 0 && c.Variant <= 10 {
			return nil
		}
	case 3:
		if c.Variant >= 0 && c.Variant <= 1 {
			return nil
		}
	case 4:
		if c.Variant >= 0 && c.Variant <= 3 {
			return nil
		}
	case 5:
		if c.Variant >= 0 && c.Variant <= 4 || c.Variant == 6 {
			return nil
		}
	case 7:
		if c.Variant >= 0 && c.Variant <= 5 {
			return nil
		}
	case 37:
		if c.Variant >= 1 && c.Variant <= 3 {
			return nil
		}
		return []string{"browser adapter supports TLS record fragmentation variants 1–3; TCP header splitting requires packet interception"}
	case 39:
		if c.Variant >= 0 && c.Variant <= 3 {
			return nil
		}
	case 38:
		if c.Variant >= 0 && c.Variant <= 2 {
			return nil
		}
	}
	return []string{"this method has no browser-originated execution adapter; its native and controlled protocol-agent modes remain available"}
}

func CalculateBrowserTLS(c Config, original []byte) (BrowserTLSPlan, error) {
	p := BrowserTLSPlan{Method: c.Method, Variant: c.Variant, Original: append([]byte(nil), original...), OriginalSHA256: hashBytes(original), HandshakeTranscriptPreserved: true}
	if BrowserTCPMethod(c.Method) || BrowserHTTPMethod(c.Method) || BrowserQUICMethod(c.Method) {
		return p, fmt.Errorf("selected browser method requires its packet or HTTP adapter, not a TLS record plan")
	}
	if missing := BrowserMethodRequirements(c); len(missing) > 0 {
		return p, fmt.Errorf("%s", missing[0])
	}
	if len(original) < 9 || original[0] != 22 || int(binary.BigEndian.Uint16(original[3:5])) != len(original)-5 || original[5] != 1 {
		return p, fmt.Errorf("browser input must contain a complete actual ClientHello record")
	}
	if len(original)-5 > 16384 || original[1] != 3 || original[2] > 3 {
		return p, fmt.Errorf("browser ClientHello record exceeds TLS plaintext bounds or has an invalid legacy version")
	}
	hello := original[5:]
	if int(hello[1])<<16|int(hello[2])<<8|int(hello[3]) != len(hello)-4 {
		return p, fmt.Errorf("fragmented or incomplete browser ClientHello requires additional stream input")
	}
	if _, err := packet.ParseClientHello(hello[4:], 4); err != nil {
		return p, err
	}
	if _, handled := BrowserExtendedTLSRequirements(c); handled {
		return calculateBrowserExtendedTLS(c, p)
	}
	if BrowserObservationMethod(c.Method) {
		p.Detail = "Observation only. The original TLS record is relayed unchanged."
	}
	if c.Method == 7 {
		p.Boundary = max(1, c.Variant)
	} else if c.Method == 37 {
		switch c.Variant {
		case 1:
			p.Boundary = 2
		case 2:
			p.Boundary = 0
		case 3:
			p.Boundary = 1
		}
	} else if c.Method == 39 {
		parsed, err := packet.ParseClientHello(hello[4:], 4)
		if err != nil {
			return p, err
		}
		for _, f := range parsed.Fields {
			if f.Name == "Visible SNI" {
				switch c.Variant {
				case 0:
					p.Boundary = f.Offset + max(1, f.Length/2)
				case 1:
					p.Boundary = f.Offset
				case 2:
					p.Boundary = f.Offset + f.Length
				case 3:
					p.Boundary = 0
				}
				break
			}
		}
		if p.Boundary == 0 && c.Variant != 3 {
			return p, fmt.Errorf("browser ClientHello has no visible SNI; encrypted or absent SNI cannot be fragmented by hostname")
		}
	}
	if c.Method == 38 {
		p.Boundary = min(16, len(hello))
	}
	// Only record boundaries change. Browser TLS handshake bytes, including
	// randoms, key shares and transcript input, are preserved exactly.
	if p.Boundary == 0 {
		p.Candidate = append([]byte(nil), original...)
	} else {
		remaining := hello
		for len(remaining) > 0 {
			n := min(p.Boundary, len(remaining))
			if c.Method != 7 && len(remaining) != len(hello) {
				n = len(remaining)
			}
			p.Candidate = append(p.Candidate, 22, original[1], original[2], byte(n>>8), byte(n))
			p.Candidate = append(p.Candidate, remaining[:n]...)
			remaining = remaining[n:]
		}
	}
	for pos := 0; pos < len(p.Candidate); {
		if c.Method == 38 {
			p.Candidate[pos+1] = 3
			p.Candidate[pos+2] = 3
			if c.Variant == 2 || c.Variant == 0 && len(p.RecordLengths)%2 == 0 {
				p.Candidate[pos+2] = 1
			}
		}
		n := int(binary.BigEndian.Uint16(p.Candidate[pos+3 : pos+5]))
		p.RecordLengths = append(p.RecordLengths, n)
		pos += 5 + n
	}
	p.CandidateSHA256 = hashBytes(p.Candidate)
	return p, nil
}

func ValidateBrowserTLS(c Config, p BrowserTLSPlan) error {
	if BrowserTCPMethod(c.Method) || BrowserHTTPMethod(c.Method) || BrowserQUICMethod(c.Method) {
		return fmt.Errorf("selected browser method requires its packet or HTTP adapter, not a TLS record plan")
	}
	if len(p.Original) < 9 || len(p.Candidate) == 0 {
		return fmt.Errorf("browser plan lacks complete TLS input")
	}
	if p.Method != c.Method || p.Variant != c.Variant || p.OriginalSHA256 != hashBytes(p.Original) || p.CandidateSHA256 != hashBytes(p.Candidate) {
		return fmt.Errorf("browser plan identity or preserved bytes changed")
	}
	if len(p.Candidate) > 1<<20 {
		return fmt.Errorf("browser record plan exceeds bound")
	}
	if missing := BrowserMethodRequirements(c); len(missing) > 0 {
		return fmt.Errorf("%s", missing[0])
	}
	if p.Original[0] != 22 || p.Original[5] != 1 || int(binary.BigEndian.Uint16(p.Original[3:5])) != len(p.Original)-5 {
		return fmt.Errorf("invalid original ClientHello record")
	}
	if len(p.Original)-5 > 16384 || p.Original[1] != 3 || p.Original[2] > 3 {
		return fmt.Errorf("invalid original ClientHello record bounds or legacy version")
	}
	hello := p.Original[5:]
	if int(hello[1])<<16|int(hello[2])<<8|int(hello[3]) != len(hello)-4 {
		return fmt.Errorf("incomplete original ClientHello handshake")
	}
	if _, err := packet.ParseClientHello(hello[4:], 4); err != nil {
		return err
	}
	if _, handled := BrowserExtendedTLSRequirements(c); handled {
		return validateBrowserExtendedTLS(c, p)
	}
	if !p.HandshakeTranscriptPreserved || p.Diagnostic {
		return fmt.Errorf("incorrect browser TLS execution semantics")
	}
	if BrowserObservationMethod(c.Method) && !bytes.Equal(p.Original, p.Candidate) {
		return fmt.Errorf("observation requires byte-for-byte unchanged browser input")
	}
	// Validate the rule directly, independently of CalculateBrowserTLS. This
	// catches planner defects as well as post-calculation plan modification.
	boundary := 0
	switch c.Method {
	case 7:
		boundary = max(1, c.Variant)
	case 37:
		switch c.Variant {
		case 1:
			boundary = 2
		case 3:
			boundary = 1
		}
	case 38:
		boundary = min(16, len(hello))
	case 39:
		if c.Variant != 3 {
			parsed, err := packet.ParseClientHello(hello[4:], 4)
			if err != nil {
				return err
			}
			found := false
			for _, field := range parsed.Fields {
				if field.Name == "Visible SNI" {
					found = true
					switch c.Variant {
					case 0:
						boundary = field.Offset + max(1, field.Length/2)
					case 1:
						boundary = field.Offset
					case 2:
						boundary = field.Offset + field.Length
					}
					break
				}
			}
			if !found || boundary <= 0 || boundary > len(hello) {
				return fmt.Errorf("no usable visible SNI boundary")
			}
		}
	}
	if p.Boundary != boundary {
		return fmt.Errorf("incorrect calculated boundary")
	}
	var handshake []byte
	record := 0
	for pos := 0; pos < len(p.Candidate); {
		if pos+5 > len(p.Candidate) || p.Candidate[pos] != 22 {
			return fmt.Errorf("invalid candidate TLS record")
		}
		n := int(binary.BigEndian.Uint16(p.Candidate[pos+3 : pos+5]))
		if n == 0 || n > 16384 || pos+5+n > len(p.Candidate) {
			return fmt.Errorf("invalid candidate TLS record length")
		}
		remaining := len(hello) - len(handshake)
		expectedLength := remaining
		if boundary > 0 && (c.Method == 7 || record == 0) {
			expectedLength = min(boundary, remaining)
		}
		if n != expectedLength || record >= len(p.RecordLengths) || p.RecordLengths[record] != n {
			return fmt.Errorf("record lengths do not implement the selected method")
		}
		major, minor := p.Original[1], p.Original[2]
		if c.Method == 38 {
			major, minor = 3, 3
			if c.Variant == 2 || c.Variant == 0 && record%2 == 0 {
				minor = 1
			}
		}
		if p.Candidate[pos+1] != major || p.Candidate[pos+2] != minor {
			return fmt.Errorf("incorrect candidate record version")
		}
		handshake = append(handshake, p.Candidate[pos+5:pos+5+n]...)
		pos += 5 + n
		record++
	}
	if record != len(p.RecordLengths) || !bytes.Equal(handshake, hello) {
		return fmt.Errorf("browser handshake transcript or record metadata changed")
	}
	return nil
}
