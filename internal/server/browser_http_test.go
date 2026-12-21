package server

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
	"medodpi/internal/experiment"
)

func TestBrowserHTTP1AdaptersReachRealEndpoint(t *testing.T) {
	type observedRequest struct {
		Method, URI, Host, Custom string
		Body                      []byte
	}
	observed := make(chan observedRequest, 1)
	endpoint := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read transformed request body: %v", err)
		}
		observed <- observedRequest{Method: r.Method, URI: r.RequestURI, Host: r.Host, Custom: r.Header.Get("X-Real-Browser"), Body: body}
		w.Header().Set("X-Real-Endpoint", "received")
		_, _ = io.WriteString(w, "application response")
	}))
	endpoint.Config.DisableGeneralOptionsHandler = true
	endpoint.Start()
	defer endpoint.Close()
	for _, id := range []int{24, 25, 26, 28, 54} {
		descriptor, err := experiment.MethodByID(id)
		if err != nil {
			t.Fatal(err)
		}
		for variant := range descriptor.Variants {
			c := experiment.Config{Method: id, Variant: variant}
			if len(experiment.BrowserHTTPMethodRequirements(c)) > 0 {
				continue
			}
			t.Run(fmt.Sprintf("method%d/variant%d", id, variant), func(t *testing.T) {
				req, _ := http.NewRequest("GET", "http://actual.test/browser?q=1", nil)
				req.Header.Set("X-Real-Browser", "preserved")
				plan, err := experiment.CalculateBrowserHTTP(c, req)
				if err != nil {
					t.Fatal(err)
				}
				conn, err := net.DialTimeout("tcp", endpoint.Listener.Addr().String(), 3*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				at := 0
				for _, n := range plan.WriteLengths {
					if err := writeBrowserBytes(conn, plan.Candidate[at:at+n]); err != nil {
						t.Fatal(err)
					}
					at += n
				}
				response, err := http.ReadResponse(bufio.NewReader(conn), req)
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				if id == 28 && variant == 2 {
					// A leading CRLF is a parser-tolerance experiment. The Go
					// endpoint rejects it before dispatching an application request.
					if err != nil || response.StatusCode != http.StatusBadRequest {
						t.Fatalf("unexpected leading-CRLF endpoint outcome: status=%d error=%v", response.StatusCode, err)
					}
					select {
					case got := <-observed:
						t.Fatalf("rejected request reached the application: %+v", got)
					default:
					}
					return
				}
				if err != nil || response.StatusCode != 200 || response.Header.Get("X-Real-Endpoint") != "received" || string(body) != "application response" {
					t.Fatalf("endpoint did not accept browser adapter output: status=%d body=%q error=%v", response.StatusCode, body, err)
				}
				got := <-observed
				wantMethod, wantURI, wantHost := "GET", "/browser?q=1", "actual.test"
				if id == 24 && variant == 5 {
					wantMethod, wantURI = "OPTIONS", "*"
				}
				if id == 25 || id == 26 && variant == 2 {
					wantURI = req.URL.String()
				}
				if id == 26 && variant == 4 {
					wantHost = ""
				}
				if id == 54 && variant == 14 {
					wantHost += "."
				}
				if got.Method != wantMethod || got.URI != wantURI || !strings.EqualFold(got.Host, wantHost) || got.Custom != "preserved" || len(got.Body) != 0 {
					t.Fatalf("browser application request drifted: %+v", got)
				}
			})
		}
	}
}

func TestBrowserH2CResponseBridgeUsesRealSession(t *testing.T) {
	for _, method := range []string{"GET", "HEAD"} {
		t.Run(method, func(t *testing.T) { testBrowserH2CResponseBridge(t, method) })
	}
}

func testBrowserH2CResponseBridge(t *testing.T, method string) {
	const actualBody = "actual upstream body"
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		(&http2.Server{}).ServeConn(conn, &http2.ServeConnOpts{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RequestURI() != "/real?x=1" {
				t.Errorf("wrong path: %s", r.URL)
			}
			if r.Method != method || r.Header.Get("X-Browser-Custom") != "application header" {
				t.Errorf("browser request changed: method=%s custom=%q", r.Method, r.Header.Get("X-Browser-Custom"))
			}
			w.Header().Set("X-Real-Response", "yes")
			w.Header().Set("Content-Length", "20")
			_, _ = io.WriteString(w, actualBody)
		})})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { conn.Close(); <-done }()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	request, _ := http.NewRequest(method, "http://actual.test/real?x=1", nil)
	request.Header.Set("X-Browser-Custom", "application header")
	plan, err := experiment.CalculateBrowserHTTP(experiment.Config{Method: 27, Variant: 0}, request)
	if err != nil {
		t.Fatal(err)
	}
	if err = writeBrowserBytes(conn, plan.Candidate); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err = relayBrowserH2Response(&output, conn, request); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(&output), request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	wantBody := actualBody
	if method == "HEAD" {
		wantBody = ""
	}
	if err != nil || response.StatusCode != 200 || response.Header.Get("X-Real-Response") != "yes" || string(body) != wantBody || response.ContentLength != int64(len(actualBody)) {
		t.Fatalf("bad bridge response %v: %q, %v", response, string(body), err)
	}
}

func TestBrowserH2CResponseAllowsGracefulGoAway(t *testing.T) {
	upstream, peer := net.Pipe()
	defer upstream.Close()
	defer peer.Close()
	_ = upstream.SetDeadline(time.Now().Add(3 * time.Second))
	_ = peer.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan error, 1)
	go func() {
		framer := http2.NewFramer(peer, nil)
		if err := framer.WriteGoAway(1, http2.ErrCodeNo, nil); err != nil {
			done <- err
			return
		}
		var block bytes.Buffer
		enc := hpack.NewEncoder(&block)
		if err := enc.WriteField(hpack.HeaderField{Name: ":status", Value: "200"}); err != nil {
			done <- err
			return
		}
		if err := framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: block.Bytes(), EndHeaders: true}); err != nil {
			done <- err
			return
		}
		done <- framer.WriteData(1, true, []byte("graceful response"))
	}()
	req, _ := http.NewRequest("GET", "http://actual.test/", nil)
	var output bytes.Buffer
	if err := relayBrowserH2Response(&output, upstream, req); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(output.String(), "graceful response") {
		t.Fatalf("lost in-flight response after graceful GOAWAY: %q", output.String())
	}
}
