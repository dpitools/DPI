package packet

import (
	"encoding/binary"
	"fmt"
)

// ClientHelloFixture is a deterministic TLS 1.2 structural fixture, not a completed session.
func ClientHelloFixture(session []byte) []byte {
	result, _ := buildClientHello("example.test", 0, session)
	return result
}
func BuildClientHello(host string, padding int) ([]byte, error) {
	return buildClientHello(host, padding, nil)
}
func buildClientHello(hostname string, padding int, session []byte) ([]byte, error) {
	if len(hostname) < 1 || len(hostname) > 253 || padding < 0 || padding > 60000 {
		return nil, fmt.Errorf("invalid hostname length or padding bound")
	}
	for _, b := range []byte(hostname) {
		if b < 33 || b > 126 {
			return nil, fmt.Errorf("fixture hostname must use printable ASCII")
		}
	}
	return buildClientHelloBytes([]byte(hostname), padding, session)
}

// BuildClientHelloSpecimen preserves arbitrary hostname bytes for offline
// conformance research. Structural serialization does not certify SNI validity.
func BuildClientHelloSpecimen(hostname []byte, padding int) ([]byte, error) {
	if len(hostname) < 1 || len(hostname) > 253 || padding < 0 || padding > 60000 {
		return nil, fmt.Errorf("invalid specimen hostname length or padding")
	}
	return buildClientHelloBytes(hostname, padding, nil)
}
func buildClientHelloBytes(hostname []byte, padding int, session []byte) ([]byte, error) {
	if len(session) > 32 {
		session = session[:32]
	}
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, byte(len(session)))
	body = append(body, session...)
	body = append(body, 0, 2, 0, 156, 1, 0)
	host := hostname
	names := append([]byte{0, 0, 0}, host...)
	binary.BigEndian.PutUint16(names[1:3], uint16(len(host)))
	sni := make([]byte, 2)
	binary.BigEndian.PutUint16(sni, uint16(len(names)))
	sni = append(sni, names...)
	ext := []byte{0, 0, 0, 0}
	binary.BigEndian.PutUint16(ext[2:4], uint16(len(sni)))
	ext = append(ext, sni...)
	if padding > 0 {
		ext = append(ext, 0, 21, byte(padding>>8), byte(padding))
		ext = append(ext, make([]byte, padding)...)
	}
	size := make([]byte, 2)
	binary.BigEndian.PutUint16(size, uint16(len(ext)))
	body = append(body, size...)
	body = append(body, ext...)
	hello := []byte{1, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}
	return append(hello, body...), nil
}
