package vpn

import (
	"strings"
	"testing"
)

func TestAuditProfileValidationBypasses(t *testing.T) {
	for _, b := range []string{
		"client\nremote example.test 1194\n<unknown>\nplugin evil\n</unknown>\n",
		"client\nremote example.test 1194\ntls-verify evil\n",
		"client\nremote example.test 1194\n\"plugin\" evil\n",
		"client\nremote example.test 1194\n<ca>\nDATA\n</cert>\n",
	} {
		if openVPNProfile([]byte(b)) == nil {
			t.Errorf("unsafe OpenVPN profile was accepted")
		}
	}
	for _, b := range []string{`{"Inbounds":[{"listen":"0.0.0.0"}]}`, `{"inbounds":{},"outbounds":[]}`, `{"inbounds":[null]}`, `{"inbounds":[{"Listen":"0.0.0.0","listen":"127.0.0.1"}]}`, `{"inbounds":[],"inbounds":[{"listen":"0.0.0.0"}]}`} {
		if jsonProfile([]byte(b)) == nil {
			t.Errorf("unsafe JSON shape accepted: %s", b)
		}
	}
	if e := openVPNProfile([]byte("client\n<connection>\nremote example.test 1194\nproto udp\n</connection>\n<ca>\nCERTIFICATE DATA\n</ca>\n")); e != nil {
		t.Errorf("valid structured profile refused: %v", e)
	}
	if e := noHookProfile([]byte("[Interface]\nPrivateKey = TEST\n[Peer]\nPublicKey = TEST\n")); e != nil {
		t.Fatal(e)
	}
	if jsonProfile([]byte(`{"inbounds":[{"type":"mixed","listen":"127.0.0.1","listen_port":1080}]}`)) != nil {
		t.Fatal("valid loopback proxy profile refused")
	}
	_ = strings.Contains
}
