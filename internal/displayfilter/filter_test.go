package displayfilter

import (
	"medodpi/internal/packet"
	"testing"
)

func TestFilterValidationAndComposition(t *testing.T) {
	p := &packet.Packet{Protocol: "TLS", HeaderLength: 20, SrcPort: 40000, DstPort: 443, Source: "10.0.0.1", Flags: "SA"}
	for _, s := range []string{"tcp", "tls and tcp.port == 443", "ip.addr == 10.0.0.1 and tcp.flags.syn == 1", "!udp", "udp or tls"} {
		f, e := Compile(s)
		if e != nil || !f(p) {
			t.Fatalf("filter %q: %v", s, e)
		}
	}
	for _, s := range []string{"tcp.port == banana", "tcp.flags.syn == 3", "invented", "tcp.port = 443"} {
		if _, e := Compile(s); e == nil {
			t.Fatalf("invalid filter accepted: %s", s)
		}
	}
}
