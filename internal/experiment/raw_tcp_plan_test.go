package experiment

import (
	"encoding/binary"
	"medodpi/internal/flow"
	"medodpi/internal/packet"
	"testing"
	"time"
)

func rawTestState() *flow.Flow {
	ci, si, cn, sn, w, ts := uint32(0xfffffff0), uint32(400), uint32(0xfffffff1), uint32(401), uint32(500000), uint32(600)
	scale := uint8(7)
	return &flow.Flow{Client: "[127.0.0.1]:12345", Server: "[127.0.0.1]:23456", Transport: "TCP", State: "ESTABLISHED", Handshake: true, Directions: [2]flow.Direction{{Initial: &ci, Next: &cn, Window: 100, Scale: &scale, TimestampOffered: true, TSRecent: &ts}, {Initial: &si, Next: &sn, Window: 200, Scale: &scale, EffectiveWindow: &w, TimestampOffered: true, TSRecent: &ts}}}
}

func TestBrowserRawPlanAllowsOnlyTheCapturedAuthorizedExternalTuple(t *testing.T) {
	state := rawTestState()
	state.Client, state.Server = "[192.0.2.10]:12345", "[198.51.100.20]:443"
	for id := 1; id <= 5; id++ {
		plan, err := BuildBrowserRawTCPPlan(Config{Method: id, Payload: "TLS-CLIENT-HELLO-DECOY"}, state, "192.0.2.10:12345", "198.51.100.20:443")
		if err != nil {
			t.Fatalf("method %d: %v", id, err)
		}
		if !plan.ExternalTarget || len(plan.Packets) != 1 {
			t.Fatalf("method %d: external plan not marked", id)
		}
		if err = ValidateRawTCPPlan(plan, time.Now()); err != nil {
			t.Fatalf("method %d validation: %v", id, err)
		}
		raw := plan.Packets[0]
		if raw[12] != 192 || raw[16] != 198 || binary.BigEndian.Uint16(raw[22:24]) != 443 {
			t.Fatalf("method %d wrong external tuple", id)
		}
	}
	if _, err := BuildRawTCPPlan(Config{Method: 1}, state, "192.0.2.10:12345", "198.51.100.20:443"); err == nil {
		t.Fatal("loopback-only planner accepted an external target")
	}
}

func TestReplaceBrowserClientHelloSNIPreservesLengthsAndChangesOnlyHostname(t *testing.T) {
	handshake, err := packet.BuildClientHello("allowed.test", 0)
	if err != nil {
		t.Fatal(err)
	}
	record := append([]byte{22, 3, 3, byte(len(handshake) >> 8), byte(len(handshake))}, handshake...)
	decoy, err := ReplaceBrowserClientHelloSNI(record, "blocked.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(decoy) != len(record) || string(decoy[5:]) == string(record[5:]) {
		t.Fatal("decoy did not preserve length and change SNI")
	}
	if _, err = ReplaceBrowserClientHelloSNI(record, "x.test"); err == nil {
		t.Fatal("unequal-length hostname accepted")
	}
	if _, err = ReplaceBrowserClientHelloSNI(record, "allowed.test"); err == nil {
		t.Fatal("same hostname accepted as decoy")
	}
}

func TestRawTCPPlanUsesCurrentConnectionAndRejectsTampering(t *testing.T) {
	for _, id := range []int{1, 2, 3, 4, 5, 6, 9, 10, 20, 21, 22, 47, 54} {
		c := Config{Method: id, Payload: "GET / HTTP/1.1\r\nHost: example.test\r\n\r\n"}
		p, err := BuildRawTCPPlan(c, rawTestState(), "127.0.0.1:12345", "127.0.0.1:23456")
		if err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		if err = ValidateRawTCPPlan(p, time.Now()); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		if ValidateRawTCPPlan(p, time.Now().Add(3*time.Second)) == nil {
			t.Fatal("stale plan accepted")
		}
		p.Packets[0][24] ^= 1
		if ValidateRawTCPPlan(p, time.Now()) == nil {
			t.Fatal("tampered candidate accepted")
		}
	}
	state := rawTestState()
	*state.Directions[0].Next++
	if _, err := BuildRawTCPPlan(Config{Method: 1}, state, "127.0.0.1:12345", "127.0.0.1:23456"); err == nil {
		t.Fatal("advanced candidate accepted")
	}
}
