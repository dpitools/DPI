package server

import (
	"medodpi/internal/experiment"
	"net"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestBrowserDestinationIsIPv4Only(t *testing.T) {
	ips := []net.IPAddr{{IP: net.ParseIP("192.0.2.1")}, {IP: net.ParseIP("2001:db8::1")}}
	for _, c := range []experiment.Config{{Method: 48}, {Method: 1}, {Method: 31}, {Method: 57, Variant: 4}} {
		address, err := browserDestinationIP(c, ips)
		if err != nil {
			t.Fatal(err)
		}
		if net.ParseIP(address).To4() == nil {
			t.Fatalf("method%d selected wrong family %s", c.Method, address)
		}
	}
	for _, c := range []experiment.Config{
		{Method: 49},
		{Method: 57, Variant: 1},
		{Method: 50, Variant: 1},
		{Method: 37, TCPResearch: &experiment.TCPResearchConfig{IPVersion: 6}},
	} {
		if _, err := browserDestinationIP(c, ips); err == nil {
			t.Fatalf("IPv6-only live adapter accepted: %+v", c)
		}
	}
	if _, err := browserDestinationIP(experiment.Config{Method: 31}, ips[1:]); err == nil {
		t.Fatal("IPv6-only DNS response accepted for a live browser target")
	}
}

func TestReceiverBrowserRequiresExactTargetAndRejectsOtherAuthorities(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser execution requires Linux")
	}
	for _, id := range []int{14, 15, 16, 17, 18, 19, 23} {
		c := experiment.Config{Method: id, Trials: 1, Confirmed: true, Execution: "live", Browser: &experiment.BrowserConfig{Browser: "manual", Listen: "127.0.0.1:18099", Mode: "DIRECT", Interface: "any", Authorized: true}}
		if err := validateBrowserRequest(c); err == nil {
			t.Fatal("receiver method accepted unscoped manual browsing", id)
		}
		c.Browser.URL = "https://example.test/"
		if err := validateBrowserRequest(c); err != nil {
			t.Fatal("receiver target rejected", err)
		}
		b := browserRun{c: c}
		request := httptest.NewRequest("CONNECT", "https://other.example:443", nil)
		request.Host = "other.example:443"
		response := httptest.NewRecorder()
		b.handleCONNECT(response, request)
		if response.Code != 403 {
			t.Fatal("receiver method processed another authority", id, response.Code)
		}
	}
}
func TestBrowserTCPProxyPathRejected(t *testing.T) {
	c := experiment.Config{Method: 47, Variant: 1, Trials: 1, Confirmed: true, Execution: "live", Browser: &experiment.BrowserConfig{Browser: "manual", Listen: "127.0.0.1:18099", URL: "https://example.test", Mode: "VPN_PROXY", Interface: "lo", Authorized: true}}
	if err := validateBrowserRequest(c); err == nil {
		t.Fatal("TCP interceptor accepted opaque proxy path")
	}
}
func TestBrowserAdapterCapabilitiesDescribePaths(t *testing.T) {
	rows := browserCapabilities()["Methods"].([]map[string]any)
	for _, row := range rows {
		if row["ID"] == 47 {
			paths := row["BrowserPaths"].([]string)
			if runtime.GOOS == "linux" && (len(paths) != 2 || paths[0] != "DIRECT") || runtime.GOOS != "linux" && len(paths) != 0 || row["BrowserScheme"] != "https" {
				t.Fatal(row)
			}
		}
		if row["ID"] == 24 && row["BrowserScheme"] != "http" {
			t.Fatal(row)
		}
	}
}
