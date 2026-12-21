package method01

import (
	"fmt"
	"net"
)

func Simulate(scenario string, seq, ack uint32, w Window, payload []byte, ipv6 bool) (Simulation, error) {
	r := Simulation{Scenario: scenario, Evidence: "SIMULATED: offline representations only; no packets transmitted and no DPI behavior established", PayloadSHA256: Hash(payload)}
	if scenario != "A" && scenario != "B" && scenario != "C" {
		return r, fmt.Errorf("scenario must be A, B or C")
	}
	if len(payload) < 1 || len(payload) > 512 {
		return r, fmt.Errorf("payload must contain 1–512 bytes")
	}
	r.Original = Classify(Segment{Sequence: seq, PayloadLength: uint32(len(payload))}, &w)
	experimental := w.Next - uint32(len(payload))
	r.Experimental = Classify(Segment{Sequence: experimental, PayloadLength: uint32(len(payload))}, &w)
	src, dst := net.ParseIP("192.0.2.1"), net.ParseIP("192.0.2.2")
	if ipv6 {
		src, dst = net.ParseIP("2001:db8::1"), net.ParseIP("2001:db8::2")
	}
	sequences := []uint32{seq}
	if scenario == "B" {
		sequences = []uint32{experimental}
	}
	if scenario == "C" {
		sequences = []uint32{experimental, seq}
	}
	for _, n := range sequences {
		raw, e := serialize(src, dst, 41000, 8080, n, ack, 65535, "PA", nil, append([]byte(nil), payload...))
		if e != nil {
			return r, e
		}
		if e = ValidatePacket(raw, payload); e != nil {
			return r, e
		}
		r.Frames = append(r.Frames, raw)
	}
	return r, nil
}
