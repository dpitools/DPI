package recognizer

import (
	"bytes"
	"fmt"
	"medodpi/internal/packet"
	"medodpi/internal/protocol/differential"
)

func Identify(input []byte) string {
	for _, prefix := range [][]byte{[]byte("GET "), []byte("POST "), []byte("HEAD "), []byte("HTTP/1.")} {
		if bytes.HasPrefix(input, prefix) {
			return "HTTP"
		}
	}
	if bytes.HasPrefix(input, []byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")) {
		return "HTTP/2"
	}
	if bytes.HasPrefix(input, []byte("SSH-")) {
		return "SSH"
	}
	if len(input) >= 5 && input[0] == 22 && input[1] == 3 {
		return "TLS"
	}
	return "UNKNOWN"
}
func Analyze(input []byte, profile string) differential.Result {
	r := differential.NewResult("RECOGNITION", profile, "MedoDPI staged protocol recognizer", len(input))
	if len(input) > differential.MaxInput {
		r.Error(0, "input exceeds 1 MiB")
		return r
	}
	if profile != "prefix" && profile != "staged" {
		r.Error(0, "unknown recognition profile")
		return r
	}
	first := Identify(input)
	final := first
	transition := -1
	if end := bytes.Index(input, []byte("\r\n\r\n")); end >= 0 && first == "HTTP" && end+4 < len(input) {
		transition = end + 4
		if profile == "staged" {
			final = Identify(input[transition:])
		}
	}
	r.Fields = map[string]any{"InitialProtocol": first, "FinalProtocol": final, "TransitionOffset": transition, "Allowlisted": final == "HTTP", "TransportEstablished": "NOT_OBSERVED", "EndpointResponse": "NOT_OBSERVED"}
	r.Normalized = map[string]any{"Protocol": final, "Allowlisted": final == "HTTP"}
	r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: "connection input", Start: 0, End: len(input)})
	r.Warnings = append(r.Warnings, "Offline recognition hypothesis; cooperating relay/protocol transition is not implemented. Bytes are never prepended to captured traffic.")
	r.Finish(len(input), len(input))
	return r
}
func Case(id, variant int) ([]byte, error) {
	if id != 41 {
		return nil, fmt.Errorf("not a protocol-recognition entry")
	}
	if variant < 0 || variant > 4 {
		return nil, fmt.Errorf("recognition variant must be 0 through 4")
	}
	if variant == 1 {
		return []byte("SSH-2.0-MedoDPI-RESEARCH\r\n"), nil
	}
	if variant == 2 {
		hello := packet.ClientHelloFixture(nil)
		return append([]byte("GET /priming HTTP/1.1\r\nHost: example.test\r\n\r\n"), append([]byte{22, 3, 3, byte(len(hello) >> 8), byte(len(hello))}, hello...)...), nil
	}
	if variant == 3 {
		return []byte("GE"), nil
	}
	if variant == 4 {
		return []byte{0, 0xff, 1, 2, 3}, nil
	}
	return []byte("GET /priming HTTP/1.1\r\nHost: example.test\r\n\r\nSSH-2.0-MedoDPI-RESEARCH\r\n"), nil
}
