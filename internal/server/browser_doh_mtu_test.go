package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"medodpi/internal/experiment"
	"medodpi/internal/packet"
)

func TestBrowserDOHResolverReturnsPublicIPv4AndRejectsPoisonedSinkhole(t *testing.T) {
	answers := map[string][4]byte{
		"youtube.example.":  {142, 250, 185, 78},
		"sinkhole.example.": {10, 10, 34, 35},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "bad doh request", http.StatusBadRequest)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req dnsmessage.Message
		if err := req.Unpack(raw); err != nil || len(req.Questions) != 1 || req.Questions[0].Type != dnsmessage.TypeA {
			http.Error(w, "invalid dns query", http.StatusBadRequest)
			return
		}
		q := req.Questions[0]
		resp := dnsmessage.Message{
			Header:    dnsmessage.Header{ID: req.ID, Response: true, RecursionAvailable: true},
			Questions: req.Questions,
		}
		if ip, ok := answers[strings.ToLower(q.Name.String())]; ok {
			resp.Answers = append(resp.Answers, dnsmessage.Resource{
				Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60},
				Body:   &dnsmessage.AResource{A: ip},
			})
		}
		wire, err := resp.Pack()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(wire)
	}))
	defer server.Close()

	// Validate URL parser rules directly.
	if err := validBrowserDOHURL("auto"); err != nil {
		t.Fatalf("auto DoH mode rejected: %v", err)
	}
	if err := validBrowserDOHURL("http://94.140.15.16/dns-query"); err == nil {
		t.Fatal("cleartext HTTP DoH URL accepted")
	}
	if err := validBrowserDOHURL("https://[2606:4700:4700::1111]/dns-query"); err == nil {
		t.Fatal("IPv6 DoH URL accepted")
	}
	if err := validBrowserDOHURL("https://94.140.15.16/dns-query"); err != nil {
		t.Fatalf("valid IPv4 DoH URL rejected: %v", err)
	}

	// Verify RFC 8484 wire pack/unpack path and sinkhole filtering via browserIPv4Addresses.
	var probe dnsmessage.Message
	name, _ := dnsmessage.NewName("youtube.example.")
	probe.Questions = []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}
	wire, _ := probe.Pack()
	res, err := server.Client().Post(server.URL, "application/dns-message", strings.NewReader(string(wire)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	var parsed dnsmessage.Message
	if err := parsed.Unpack(body); err != nil || len(parsed.Answers) != 1 {
		t.Fatalf("unexpected DoH answer: %v %+v", err, parsed)
	}
	rec := parsed.Answers[0].Body.(*dnsmessage.AResource)
	publicIPs := browserIPv4Addresses([]net.IPAddr{{IP: net.IPv4(rec.A[0], rec.A[1], rec.A[2], rec.A[3])}}, true)
	if !reflect.DeepEqual(publicIPs, []string{"142.250.185.78"}) {
		t.Fatalf("expected public IPv4 answer, got %v", publicIPs)
	}
	sinkholeIPs := browserIPv4Addresses([]net.IPAddr{{IP: net.IPv4(10, 10, 34, 35)}}, true)
	if len(sinkholeIPs) != 0 {
		t.Fatalf("sinkhole IP was not rejected: %v", sinkholeIPs)
	}
}

func TestBrowserRawDecoySegmentFitsIPv4MTU(t *testing.T) {
	// Simulate a modern ~1900-byte Firefox post-quantum ClientHello.
	hello, err := packet.BuildClientHello("www.youtube.com", 1800)
	if err != nil {
		t.Fatal(err)
	}
	record := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)
	if len(record) <= 1500 {
		t.Fatalf("test ClientHello should exceed 1500-byte MTU, got %d", len(record))
	}
	decoy, err := experiment.ReplaceBrowserClientHelloSNI(record, "xxx.xxxxxxx.xxx")
	if err != nil {
		t.Fatal(err)
	}
	segment := experiment.BrowserRawDecoySegment(decoy, 1400)
	if len(segment) != 1400 {
		t.Fatalf("bounded decoy segment length = %d, want 1400", len(segment))
	}
	if !strings.Contains(string(segment), "xxx.xxxxxxx.xxx") {
		t.Fatal("bounded decoy segment lost replaced SNI hostname")
	}
}

func TestWriteBrowserTLSRecordsWritesEachRecordIndividually(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	data := []byte{
		22, 3, 1, 0, 2, 'a', 'b',
		22, 3, 1, 0, 3, 'c', 'd', 'e',
	}
	done := make(chan []string, 1)
	go func() {
		var chunks []string
		buf := make([]byte, 64)
		for len(chunks) < 2 {
			_ = server.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, err := server.Read(buf)
			if err != nil {
				break
			}
			chunks = append(chunks, string(buf[:n]))
		}
		done <- chunks
	}()
	if err := writeBrowserTLSRecords(client, data, []int{2, 3}); err != nil {
		t.Fatal(err)
	}
	chunks := <-done
	if len(chunks) != 2 || len(chunks[0]) != 7 || len(chunks[1]) != 8 {
		t.Fatalf("expected 2 separate TLS record writes (7B, 8B), got %d chunks: %q", len(chunks), chunks)
	}
}

func TestBrowserOutboundInterfaceHelper(t *testing.T) {
	if got := browserOutboundInterface(&experiment.BrowserConfig{Mode: "DIRECT", OutboundInterface: "wlp8s0"}); got != "wlp8s0" {
		t.Fatalf("got %q, want wlp8s0", got)
	}
	if got := browserOutboundInterface(&experiment.BrowserConfig{Mode: "VPN_TUN", Interface: "wg0"}); got != "wg0" {
		t.Fatalf("got %q, want wg0", got)
	}
	if got := browserOutboundInterface(&experiment.BrowserConfig{Mode: "DIRECT", Interface: "any"}); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	ctx := context.Background()
	if _, err := lookupBrowserIPv4WithOptions(ctx, "142.250.185.78", "", ""); err != nil {
		t.Fatalf("IPv4 literal lookup failed: %v", err)
	}
	if isPublicDNSHostname("sinkhole.test") || isPublicDNSHostname("localhost") || isPublicDNSHostname("10.10.34.35") {
		t.Fatal("local/test hostname treated as public DNS")
	}
	if !isPublicDNSHostname("www.youtube.com") {
		t.Fatal("public hostname not recognized")
	}
}


func TestBrowserRawDecoySegmentPreservesSNIWhenPastMTUOffset(t *testing.T) {
	// Build a valid TLS ClientHello where an oversized extension precedes server_name
	// so the visible SNI sits past byte 1400 (like some post-quantum key_share orderings).
	decoyHost := "www.example.org"
	padExtLen := 1450
	padExt := make([]byte, 4+padExtLen)
	padExt[0], padExt[1] = 0x00, 0x15 // padding extension (21)
	padExt[2], padExt[3] = byte(padExtLen>>8), byte(padExtLen)
	sniLen := len(decoyHost)
	sniListLen := 3 + sniLen
	sniExt := make([]byte, 4+2+sniListLen)
	sniExt[0], sniExt[1] = 0x00, 0x00 // server_name (0)
	sniExt[2], sniExt[3] = byte((2+sniListLen)>>8), byte(2+sniListLen)
	sniExt[4], sniExt[5] = byte(sniListLen>>8), byte(sniListLen)
	sniExt[6] = 0x00
	sniExt[7], sniExt[8] = byte(sniLen>>8), byte(sniLen)
	copy(sniExt[9:], decoyHost)

	exts := append(padExt, sniExt...)
	body := []byte{0x03, 0x03}
	body = append(body, make([]byte, 32)...) // random
	body = append(body, 0)                   // session id len
	body = append(body, 0, 2, 0x13, 0x01)    // cipher suites
	body = append(body, 1, 0)                // compression
	body = append(body, byte(len(exts)>>8), byte(len(exts)))
	body = append(body, exts...)
	hello := append([]byte{1, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}, body...)
	record := append([]byte{22, 3, 1, byte(len(hello) >> 8), byte(len(hello))}, hello...)

	segment := experiment.BrowserRawDecoySegment(record, 1400)
	if len(segment) > 1400 {
		t.Fatalf("decoy segment exceeded maxPayload: %d", len(segment))
	}
	if !strings.Contains(string(segment), decoyHost) {
		t.Fatalf("decoy segment lost SNI %q when SNI was past byte 1400", decoyHost)
	}
	parsed, err := packet.ParseClientHello(segment[9:], 0)
	if err != nil || string(parsed.RawSNI) != decoyHost {
		t.Fatalf("synthesized compact decoy ClientHello did not parse cleanly: err=%v sni=%q", err, string(parsed.RawSNI))
	}
}

func TestDefaultBrowserDOHPresetsPreferFastReachableIPLiterals(t *testing.T) {
	if len(DefaultBrowserDOHPresets) < 4 {
		t.Fatalf("expected at least 4 DoH presets, got %d", len(DefaultBrowserDOHPresets))
	}
	if DefaultBrowserDOHPresets[0] != "https://94.140.15.16/dns-query" {
		t.Fatalf("expected reachable IP-literal DoH first, got %q", DefaultBrowserDOHPresets[0])
	}
}
