package experiment

import (
	"bufio"
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

func TestBrowserHTTPPlansUseActualRequest(t *testing.T) {
	for _, c := range []Config{{Method: 24, Variant: 1}, {Method: 24, Variant: 3}, {Method: 24, Variant: 4}, {Method: 25, Variant: 1}, {Method: 26, Variant: 1}, {Method: 26, Variant: 2}, {Method: 26, Variant: 4}, {Method: 28, Variant: 0}, {Method: 28, Variant: 2}, {Method: 28, Variant: 3}, {Method: 54, Variant: 0}, {Method: 54, Variant: 1}, {Method: 54, Variant: 8}, {Method: 54, Variant: 10}, {Method: 54, Variant: 19}} {
		req, _ := http.NewRequest("GET", "http://actual.test/a?q=real", nil)
		req.Header.Set("Proxy-Authorization", "secret")
		req.Header.Set("Connection", "X-Remove")
		req.Header.Set("X-Remove", "secret")
		plan, err := CalculateBrowserHTTP(c, req)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if bytes.Contains(plan.Candidate, []byte("secret")) || (c.Method != 26 || c.Variant != 4) && !bytes.Contains(plan.Candidate, []byte("actual.test")) || !bytes.Contains(plan.Candidate, []byte("/a?q=real")) {
			t.Fatalf("request drift: %s", plan.Candidate)
		}
		if err = ValidateBrowserHTTP(c, req, plan); err != nil {
			t.Fatal(err)
		}
		sum := 0
		for _, n := range plan.WriteLengths {
			sum += n
		}
		if sum != len(plan.Candidate) {
			t.Fatal("invalid write boundaries")
		}
		plan.Candidate[0] ^= 1
		if ValidateBrowserHTTP(c, req, plan) == nil {
			t.Fatal("mutated plan accepted")
		}
	}
}

func TestBrowserHTTPRejectsBodyAndAmbiguousAuthority(t *testing.T) {
	for _, mutate := range []func(*http.Request){func(r *http.Request) { r.Host = "other.test" }, func(r *http.Request) { r.Header.Set("Host", "other.test") }, func(r *http.Request) { r.ContentLength = 1 }, func(r *http.Request) { r.Method = "POST" }, func(r *http.Request) { r.URL.Scheme = "https" }} {
		req, _ := http.NewRequest("GET", "http://actual.test/", nil)
		mutate(req)
		if _, err := CalculateBrowserHTTP(Config{Method: 25, Variant: 1}, req); err == nil {
			t.Fatal("ambiguous or opaque request accepted")
		}
	}
}

func TestBrowserHTTP2PlanUsesBrowserAuthorityAndPath(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://actual.test/research?browser=1", nil)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("X-Browser-Custom", "preserved")
	req.Header.Add("Connection", "X-Hop-One")
	req.Header.Add("Connection", "X-Hop-Two")
	req.Header.Set("X-Hop-One", "removed")
	req.Header.Set("X-Hop-Two", "removed")
	req.Header.Set("Proxy-Authorization", "removed")
	c := Config{Method: 27, Variant: 0}
	p, err := CalculateBrowserHTTP(c, req)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(p.Candidate, []byte(http2.ClientPreface)) {
		t.Fatal("missing h2 preface")
	}
	fr := http2.NewFramer(nil, bufio.NewReader(bytes.NewReader(p.Candidate[len(http2.ClientPreface):])))
	fr.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	if _, err = fr.ReadFrame(); err != nil {
		t.Fatal(err)
	}
	f, err := fr.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	headers := f.(*http2.MetaHeadersFrame)
	fields := map[string]string{}
	for _, h := range headers.Fields {
		fields[h.Name] = h.Value
	}
	if fields[":authority"] != "actual.test" || fields[":path"] != "/research?browser=1" || !headers.StreamEnded() {
		t.Fatalf("wrong browser input: %v", fields)
	}
	if fields["x-browser-custom"] != "preserved" || fields["x-hop-one"] != "" || fields["x-hop-two"] != "" || fields["proxy-authorization"] != "" || fields["connection"] != "" {
		t.Fatalf("browser headers were dropped or proxy headers leaked: %v", fields)
	}
	if err = ValidateBrowserHTTP(c, req, p); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserHTTP2PlanSplitsLargeHeaderBlocks(t *testing.T) {
	req, _ := http.NewRequest("GET", "http://actual.test/large", nil)
	for i := 0; i < 80; i++ {
		req.Header.Set(fmt.Sprintf("X-Browser-%03d", i), strings.Repeat(fmt.Sprintf("%08x", i*7919), 40))
	}
	p, err := CalculateBrowserHTTP(Config{Method: 27, Variant: 0}, req)
	if err != nil {
		t.Fatal(err)
	}
	fr := http2.NewFramer(nil, bytes.NewReader(p.Candidate[len(http2.ClientPreface):]))
	fr.SetMaxReadFrameSize(16384)
	if _, err := fr.ReadFrame(); err != nil {
		t.Fatal(err)
	}
	first, err := fr.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	headers := first.(*http2.HeadersFrame)
	if headers.HeadersEnded() {
		t.Fatal("large HPACK block did not need a CONTINUATION frame")
	}
	block := append([]byte(nil), headers.HeaderBlockFragment()...)
	for !headers.HeadersEnded() {
		f, err := fr.ReadFrame()
		if err != nil {
			t.Fatal(err)
		}
		continuation, ok := f.(*http2.ContinuationFrame)
		if !ok || continuation.StreamID != 1 {
			t.Fatalf("invalid continuation: %T", f)
		}
		block = append(block, continuation.HeaderBlockFragment()...)
		if continuation.HeadersEnded() {
			break
		}
	}
	fields, err := hpack.NewDecoder(4096, nil).DecodeFull(block)
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 84 {
		t.Fatalf("lost browser header fields: %d", len(fields))
	}
	if err = ValidateBrowserHTTP(Config{Method: 27, Variant: 0}, req, p); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserHTTPNormalizesDefaultPort80Authority(t *testing.T) {
	req, err := http.NewRequest("GET", "http://example.test:80/check", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "example.test"
	plan, err := CalculateBrowserHTTP(Config{Method: 25, Variant: 1}, req)
	if err != nil {
		t.Fatalf("default :80 Host normalization failed: %v", err)
	}
	if err := ValidateBrowserHTTP(Config{Method: 25, Variant: 1}, req, plan); err != nil {
		t.Fatalf("ValidateBrowserHTTP failed: %v", err)
	}
}
