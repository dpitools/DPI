package experiment

import (
	"bytes"
	"fmt"
	"net"

	"medodpi/internal/protocol/quicengine"
)

func BrowserQUICMethod(id int) bool {
	switch id {
	case 31, 32, 33, 34, 42, 45, 46, 50:
		return true
	}
	return false
}

func BrowserQUICMethodRequirements(c Config) []string {
	method, err := MethodByID(c.Method)
	if err != nil || c.Variant < 0 || c.Variant >= len(method.Variants) {
		return []string{"Select a registered QUIC/UDP variant"}
	}
	switch c.Method {
	case 31, 32, 33, 34, 45:
	case 46:
		if c.Variant == 2 || c.Variant == 9 {
			return []string{"Splitting into additional QUIC packets needs browser-owned packet-number allocation; the relay cannot invent packet numbers"}
		}
	case 42:
		return []string{"Browser QUIC migration needs browser transport and peer cooperation for authenticated path validation; a UDP relay address change cannot establish migration"}
	case 50:
		if c.Variant > 1 {
			return []string{"Malformed UDP header variants require raw UDP interception; a datagram socket supplies kernel-owned UDP length/checksum fields"}
		}
	default:
		return []string{"Method has no browser QUIC datagram adapter"}
	}
	if c.Browser != nil {
		if c.Browser.Browser == "manual" {
			return []string{"QUIC requires the dedicated Chromium browser with its target mapped to the owned UDP relay; HTTP proxy configuration cannot carry QUIC"}
		}
		if c.Browser.Mode != "DIRECT" && c.Browser.Mode != "VPN_TUN" {
			return []string{"QUIC browser relay supports DIRECT or VPN_TUN; HTTP/SOCKS CONNECT transports cannot carry browser UDP"}
		}
	}
	return nil
}

type BrowserQUICPlan struct {
	Method, Variant                          int
	Original, Candidate                      []byte
	OriginalSHA256, CandidateSHA256          string
	Diagnostic, HandshakeTranscriptPreserved bool
	Detail                                   string
}

func BrowserQUICOperation(c Config) (diagnostic, transcriptPreserved bool) {
	diagnostic = c.Method != 50 && !(c.Method == 45 && c.Variant == 1) && !(c.Method == 46 && (c.Variant == 0 || c.Variant == 1 || c.Variant == 3 || c.Variant == 5 || c.Variant == 10))
	transcriptPreserved = c.Method != 34 && !(c.Method == 32 && c.Variant == 1) && !(c.Method == 33 && c.Variant != 2) && !(c.Method == 46 && (c.Variant == 4 || c.Variant == 6 || c.Variant == 7 || c.Variant == 8))
	return
}

func CalculateBrowserQUIC(c Config, datagram []byte) (BrowserQUICPlan, error) {
	p := BrowserQUICPlan{Method: c.Method, Variant: c.Variant, Original: append([]byte(nil), datagram...), OriginalSHA256: hashBytes(datagram)}
	if missing := BrowserQUICMethodRequirements(c); len(missing) > 0 {
		return p, fmt.Errorf("%s", missing[0])
	}
	if len(datagram) < 1200 || len(datagram) > 65507 {
		return p, fmt.Errorf("first browser Initial datagram must contain 1200 through 65507 bytes")
	}
	header, err := quicengine.ParseHeader(datagram, 0)
	if err != nil || header.Type != "Initial" || header.Version != quicengine.Version1 {
		return p, fmt.Errorf("browser operation requires a QUICv1 client Initial")
	}
	// Other coalesced encryption levels are opaque to the Initial adapter.
	// Authenticate the packet being edited and preserve the suffix verbatim.
	if report := quicengine.Analyze(datagram[:header.Length], "strict"); !report.Authenticated {
		return p, fmt.Errorf("browser Initial failed AEAD authentication")
	}
	p.Diagnostic, p.HandshakeTranscriptPreserved = BrowserQUICOperation(c)
	if c.Method == 50 || c.Method == 45 && c.Variant == 1 || c.Method == 46 && c.Variant == 1 {
		p.Candidate = append([]byte(nil), datagram...)
		p.Detail = "Unchanged browser QUIC/UDP control; all datagram bytes are preserved. Socket family is selected by the method."
	} else {
		p.Candidate, err = quicengine.MutateClientInitial(datagram, c.Method, c.Variant)
		if err != nil {
			return p, err
		}
		p.Detail = "Replacement derives from the actual first browser Initial, using its connection IDs and packet number. Selected frame/header/SNI mutation may cause protocol rejection. Later retransmissions pass unchanged. Dedicated browser and first validated loopback peer are correlated by the random relay port; OS process ownership is not verified."
	}
	p.CandidateSHA256 = hashBytes(p.Candidate)
	return p, nil
}

func ValidateBrowserQUIC(c Config, p BrowserQUICPlan) error {
	expected, err := CalculateBrowserQUIC(c, p.Original)
	if err != nil {
		return err
	}
	if expected.Method != p.Method || expected.Variant != p.Variant || !bytes.Equal(expected.Candidate, p.Candidate) || expected.OriginalSHA256 != p.OriginalSHA256 || expected.CandidateSHA256 != p.CandidateSHA256 || expected.Diagnostic != p.Diagnostic || expected.HandshakeTranscriptPreserved != p.HandshakeTranscriptPreserved || expected.Detail != p.Detail {
		return fmt.Errorf("QUIC browser plan differs from the actual datagram and selected operation")
	}
	return nil
}

func BrowserQUICNetwork(c Config) string {
	if c.Method == 50 && c.Variant == 1 {
		return "udp6"
	}
	return "udp4"
}
func BrowserQUICIP(c Config, ips []net.IPAddr) string {
	for _, ip := range ips {
		if BrowserQUICNetwork(c) == "udp4" && ip.IP.To4() != nil {
			return ip.IP.To4().String()
		}
		if BrowserQUICNetwork(c) == "udp6" && ip.IP.To4() == nil && ip.IP.To16() != nil {
			return ip.IP.String()
		}
	}
	return ""
}
