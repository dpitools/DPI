package vpn

import (
	"medodpi/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCredentialBearingHookProfilesRefused(t *testing.T) {
	for _, hook := range []string{"PostUp = sh evil", "POSTUP\t= sh evil", "PreDown=sh evil"} {
		b := []byte("[Interface]\nPrivateKey=test\n" + hook + "\n[Peer]\nPublicKey=test\n")
		if noHookProfile(b) == nil {
			t.Fatal("WireGuard hook accepted")
		}
	}
	for _, hook := range []string{"plugin foo.dll", "--plugin foo.dll", "up evil"} {
		if openVPNProfile([]byte("client\nremote example.test 1194\n"+hook)) == nil {
			t.Fatal("OpenVPN hook accepted")
		}
	}
	if jsonProfile([]byte(`{"inbounds":[{"listen":"0.0.0.0","port":1080}]}`)) == nil {
		t.Fatal("public proxy bind accepted")
	}
}
func TestConservativeTrafficPath(t *testing.T) {
	routes := []Route{{Destination: "0.0.0.0/0", Interface: "ethernet"}, {Destination: "10.0.0.0/8", Interface: "wg-test"}}
	ifaces := []VPNInterface{{Name: "wg-test", ConfirmedTunnel: true}}
	a := ObservePath("10.2.3.4", "wg-test", routes, ifaces, nil)
	if a.Classification != "VPN_TUN" || a.Layer != "INNER" {
		t.Fatal("confirmed inner route")
	}
	b := ObservePath("1.1.1.1", "ethernet", routes, ifaces, []Instance{{Provider: "xray", State: "PROCESS_OBSERVED"}})
	if b.Classification != "VPN_UNKNOWN" {
		t.Fatal("process presence is not route proof")
	}
	c := ObservePath("example.test", "", routes, ifaces, nil)
	if c.Confidence != "unknown" {
		t.Fatal("invalid destination classification")
	}
}
func TestProfileSecretsStayOutsideDatabase(t *testing.T) {
	dir := t.TempDir()
	s, e := storage.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.DB.Close()
	m := New(dir, s)
	secret := "SECRET_TEST_KEY_NOT_REAL"
	p, e := m.Import("wireguard", "Test profile", "[Interface]\nPrivateKey = "+secret+"\n[Peer]\nPublicKey = TEST\n")
	if e != nil {
		t.Fatal(e)
	}
	if p.File != "" {
		t.Fatal("private file location must not be returned")
	}
	rows, _ := s.List("vpn_profile")
	if strings.Contains(string(rows[0]), secret) {
		t.Fatal("secret in database metadata")
	}
	profiles, _ := filepath.Glob(filepath.Join(dir, "vpn/profiles/*"))
	if len(profiles) != 1 {
		t.Fatal("protected profile missing")
	}
	b, _ := os.ReadFile(profiles[0])
	if !strings.Contains(string(b), secret) {
		t.Fatal("profile was not preserved")
	}
	if _, e = m.Connect(p.ID, false); e == nil {
		t.Fatal("connect without confirmation allowed")
	}
	if e = m.Disconnect("external-session", true); e == nil {
		t.Fatal("external session control allowed")
	}
}
