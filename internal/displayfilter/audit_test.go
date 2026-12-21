package displayfilter

import (
	"medodpi/internal/packet"
	"testing"
)

func TestAuditMissingFieldsAndOperators(t *testing.T) {
	arp := &packet.Packet{Protocol: "ARP"}
	for _, expr := range []string{"tcp.flags.syn == 0", "tcp.flags.syn != 1", "tcp.port != 443"} {
		f, e := Compile(expr)
		if e != nil {
			t.Fatal(e)
		}
		if f(arp) {
			t.Errorf("missing TCP field matched %s", expr)
		}
	}
	p := &packet.Packet{HeaderLength: 20, Protocol: "TLS", DstPort: 443}
	for _, expr := range []string{"tcp.port!=80", "tcp and (tls or dns)", "not udp and tls"} {
		f, e := Compile(expr)
		if e != nil || !f(p) {
			t.Errorf("valid filter failed %s: %v", expr, e)
		}
	}
	for _, expr := range []string{"tcp and", "or tcp", "!", "tcp ==", "tcp.port == 443 == 80", "tcp and (tls"} {
		if _, e := Compile(expr); e == nil {
			t.Errorf("invalid filter accepted %s", expr)
		}
	}
}
func TestAuditNetworkProtocolSurvivesApplicationDecode(t *testing.T) {
	p := &packet.Packet{Protocol: "TLS", HeaderLength: 20, Source: "2001:db8::1", Destination: "2001:db8::2"}
	f, e := Compile("ipv6")
	if e != nil || !f(p) {
		t.Fatal("IPv6 packet hidden behind TLS classification")
	}
	if _, e = Compile("ip.addr == definitely-not-an-ip"); e == nil {
		t.Fatal("invalid IP filter accepted")
	}
}
