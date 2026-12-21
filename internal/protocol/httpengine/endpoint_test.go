package httpengine

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// This validates one actual local endpoint implementation, not a remote proxy
// or censor. No request is sent to any hostname contained in an artifact.
func TestControlledHTTPServerObservesAuthorityAndMessageBoundaries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, r.Host+" "+r.URL.Path)
	}))
	defer server.Close()
	for _, id := range []int{24, 25, 26, 28} {
		t.Run(string(rune('A'+id-24)), func(t *testing.T) {
			input, e := Case(id, 0)
			if e != nil {
				t.Fatal(e)
			}
			c, e := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			if _, e = c.Write(input); e != nil {
				t.Fatal(e)
			}
			reference := Analyze(input, "reference")
			parsed := messages(reference)
			reader := bufio.NewReader(c)
			if len(parsed) == 0 {
				t.Fatal("reference parsed no requests")
			}
			for _, request := range parsed {
				response, e := http.ReadResponse(reader, nil)
				if e != nil {
					t.Fatal(e)
				}
				body, e := io.ReadAll(response.Body)
				response.Body.Close()
				if e != nil {
					t.Fatal(e)
				}
				if response.StatusCode != 200 {
					t.Fatalf("local endpoint rejected method %d with status %d", id, response.StatusCode)
				}
				if request.URIHost != "" && request.Host != request.URIHost {
					t.Fatal("reference authority disagreement")
				}
				target := request.Target
				if request.URIHost != "" {
					target = "/research"
				}
				expected := request.Host + " " + target
				if string(body) != expected {
					t.Fatalf("method %d endpoint returned %q; reference expected %q", id, body, expected)
				}
			}
			t.Logf("method %d: actual Go HTTP endpoint processed %d requests matching reference parser boundaries/authority; no censor was involved", id, len(parsed))
		})
	}
}
