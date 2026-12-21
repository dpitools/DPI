package dnsengine

import (
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// This is an actual UDP exchange with an isolated resolver test service using
// x/net/dnsmessage. It validates that endpoint alone, not public resolvers.
func TestControlledDNSResolverProcessesBaselineAndReturnsExpectedAnswer(t *testing.T) {
	listener, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		_ = listener.SetReadDeadline(time.Now().Add(2 * time.Second))
		buffer := make([]byte, 65535)
		n, peer, e := listener.ReadFrom(buffer)
		if e != nil {
			done <- e
			return
		}
		var parser dnsmessage.Parser
		header, e := parser.Start(buffer[:n])
		if e != nil {
			done <- e
			return
		}
		questions, e := parser.AllQuestions()
		if e != nil {
			done <- e
			return
		}
		builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: header.ID, Response: true, RecursionDesired: header.RecursionDesired, RecursionAvailable: true})
		if e = builder.StartQuestions(); e != nil {
			done <- e
			return
		}
		for _, q := range questions {
			if e = builder.Question(q); e != nil {
				done <- e
				return
			}
		}
		if e = builder.StartAnswers(); e != nil {
			done <- e
			return
		}
		if e = builder.AResource(dnsmessage.ResourceHeader{Name: questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 30}, dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}); e != nil {
			done <- e
			return
		}
		response, e := builder.Finish()
		if e != nil {
			done <- e
			return
		}
		_, e = listener.WriteTo(response, peer)
		done <- e
	}()
	c, e := net.DialTimeout("udp", listener.LocalAddr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	query, _ := Case(29, 1)
	if _, e = c.Write(query); e != nil {
		t.Fatal(e)
	}
	reply := make([]byte, 65535)
	n, e := c.Read(reply)
	if e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	report := Analyze(reply[:n], "strict", "udp")
	if !report.Complete {
		t.Fatalf("resolver response malformed: %+v", report.Errors)
	}
	m := report.Fields["Messages"].([]Message)[0]
	if !m.Header.QR || m.Header.ID != 0x4d44 || len(m.Questions) != 1 || m.Questions[0].Name != "endpoint.test" || len(m.Records) != 1 || m.Records[0].Parsed["Address"] != "127.0.0.1" {
		t.Fatalf("wrong resolver answer: %+v", m)
	}
	t.Log("method 29/30 unmodified baseline: actual loopback UDP resolver test-service returned the expected question, transaction ID and A answer; experimental resolver compatibility remains unmeasured")
}
