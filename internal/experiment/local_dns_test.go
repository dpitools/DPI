package experiment

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestDNSLocalEndpointsBaselineCandidateAndRejection(t *testing.T) {
	for _, transport := range []string{"udp", "tcp"} {
		for _, id := range []int{29, 30} {
			for _, variant := range []int{0, 1, 3} {
				c := defaults(Config{Method: id, Variant: variant, Transport: transport})
				a, e := makeAdvancedArtifacts(c)
				if e != nil {
					t.Fatal(e)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				b, r, e := runDNSLocal(ctx, c, a)
				cancel()
				if e != nil {
					t.Fatal(e)
				}
				if b == nil || !b.ApplicationSucceeded || b.RequestSHA256 == "" || b.ResponseSHA256 != b.ExpectedResponseSHA256 {
					t.Fatalf("method %d %s baseline failed: %+v", id, transport, b)
				}
				if r == nil || r.Address == "" || r.InputBytes != len(a.Input) {
					t.Fatal("candidate observation absent")
				}
				if variant == 1 && !r.ApplicationSucceeded {
					t.Fatalf("method %d %s baseline candidate failed: %+v", id, transport, r)
				}
				if id == 29 && variant == 0 && (r.ApplicationSucceeded || !strings.Contains(r.Error, "too many pointers")) {
					t.Fatalf("deep query did not expose measured pointer limit: %+v", r)
				}
				if id == 30 && variant == 0 && (r.ApplicationSucceeded || r.ProtocolAccepted || r.Outcome != "ENDPOINT_REJECTED") {
					t.Fatalf("malformed counts not rejected: %+v", r)
				}
				if r.ApplicationSucceeded && r.ResponseSHA256 != r.ExpectedResponseSHA256 {
					t.Fatal("application success lacks exact answer hash")
				}
				host, _, e := net.SplitHostPort(r.Address)
				if e != nil || host != "127.0.0.1" {
					t.Fatal("non-loopback resolver")
				}
				t.Logf("method %d transport %s variant %d: %s (%s)", id, transport, variant, r.Outcome, r.Error)
			}
		}
	}
}
func TestDNSLocalCancellationAndInvalidTransport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e := runDNSLocal(ctx, Config{}, advancedArtifacts{}); e == nil {
		t.Fatal("pre-cancelled DNS endpoint started")
	}
	if _, _, e := runDNSLocal(context.Background(), Config{Transport: "sctp"}, advancedArtifacts{}); e == nil {
		t.Fatal("invalid transport")
	}
	for _, transport := range []string{"udp", "tcp"} {
		c := defaults(Config{Method: 30, Transport: transport})
		a, e := makeAdvancedArtifacts(c)
		if e != nil {
			t.Fatal(e)
		}
		a.Input = []byte{0}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(50*time.Millisecond, cancel)
		started := time.Now()
		_, _, _ = runDNSLocal(ctx, c, a)
		cancel()
		if time.Since(started) > time.Second {
			t.Fatalf("%s cancellation did not release blocked operation", transport)
		}
	}
}

func FuzzLocalDNSReply(f *testing.F) {
	for _, id := range []int{29, 30} {
		for _, variant := range []int{0, 1, 3} {
			a, e := makeAdvancedArtifacts(defaults(Config{Method: id, Variant: variant}))
			if e == nil {
				f.Add(a.Input)
			}
		}
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 65535 {
			t.Skip()
		}
		reply := localDNSReply(input)
		if len(reply) > 65535 {
			t.Fatal("reply exceeds DNS bound")
		}
	})
}
