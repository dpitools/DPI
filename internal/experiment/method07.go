package experiment

import "medodpi/internal/packet"

func init() { registerBuilder(7, method07) }

// ClientHelloFixture creates a deterministic, structurally valid TLS 1.2 hello.
// It is not a completed TLS session or evidence of endpoint interoperability.
func ClientHelloFixture(session []byte) []byte { return packet.ClientHelloFixture(session) }
func method07(c Config) []Spec {
	p := common(c)
	n := c.Variant
	if n < 1 || n > 5 {
		n = 1
	}
	hello := ClientHelloFixture(nil)
	var records []byte
	for len(hello) > 0 {
		k := min(n, len(hello))
		records = append(records, 22, 3, 3, 0, byte(k))
		records = append(records, hello[:k]...)
		hello = hello[k:]
	}
	p.Payload = records
	return []Spec{p}
}
