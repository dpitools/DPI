package experiment

import (
	"fmt"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
)

// receiverHandshake derives server-to-client experiments from a genuine reply
// for this marked socket. The kernel still owns both endpoint sequence spaces.
// Only the first matching SYN/ACK is changed; retransmissions pass unchanged.
func (t *BrowserTCPTransformer) receiverHandshake(ip gopacket.NetworkLayer, tcp *layers.TCP) (BrowserTCPPacketAction, error) {
	a := BrowserTCPPacketAction{Replace: true}
	q := cloneBrowserTCP(tcp)
	add := func(segment layers.TCP, payload []byte) error {
		raw, err := browserEncodeTCP(ip, segment, payload)
		if err == nil {
			a.Packets = append(a.Packets, raw)
		}
		return err
	}
	switch t.config.Method {
	case 14:
		a.Operation = "RECEIVER_SYN_THEN_SYN_WITH_PAYLOAD"
		q.ACK, q.Ack = false, 0
		if err := add(q, nil); err != nil {
			return a, err
		}
		return a, add(q, []byte("X"))
	case 15:
		if t.config.Variant == 1 {
			return BrowserTCPPacketAction{Operation: "RECEIVER_UNCHANGED_SYN_ACK_CONTROL"}, nil
		}
		a.Operation = "RECEIVER_CORRUPTED_SYN_ACK_ACKNOWLEDGEMENT"
		q.Ack += 100000
		if t.config.Variant >= 2 {
			var err error
			q.Options, err = receiverTimestampLayout(tcp.Options, t.config.Variant-2)
			if err != nil {
				return a, err
			}
			q.Padding = nil
		}
		return a, add(q, tcp.Payload)
	case 16:
		a.Operation = "RECEIVER_BAD_ACK_THEN_PAYLOAD_SYN_ACK"
		q.Ack += 100000
		if err := add(q, nil); err != nil {
			return a, err
		}
		if err := add(cloneBrowserTCP(tcp), []byte("X")); err != nil {
			return a, err
		}
		if t.config.Variant == 1 {
			a.Packets[0], a.Packets[1] = a.Packets[1], a.Packets[0]
			a.Operation = "RECEIVER_PAYLOAD_SYN_ACK_THEN_BAD_ACK"
		}
	case 17:
		a.Operation = "RECEIVER_WINDOW_10_WITHOUT_WINDOW_SCALE"
		q.Window = 10
		q.Options = nil
		q.Padding = nil
		for _, option := range tcp.Options {
			if option.OptionType == layers.TCPOptionKindEndList {
				break
			}
			if option.OptionType != layers.TCPOptionKindWindowScale {
				q.Options = append(q.Options, option)
			}
		}
		return a, add(q, tcp.Payload)
	case 18:
		a.Operation = "RECEIVER_PAYLOAD_SYN_ACK_COPIES"
		count := t.config.Variant
		if count == 0 {
			count = 3
		}
		for n := 0; n < count; n++ {
			if err := add(q, []byte("LAB")); err != nil {
				return a, err
			}
		}
	case 19:
		a.Operation = "RECEIVER_NULL_FLAGS_THEN_GENUINE_SYN_ACK"
		q.FIN, q.SYN, q.RST, q.PSH, q.ACK, q.URG, q.ECE, q.CWR, q.NS = false, false, false, false, false, false, false, false, false
		q.Urgent = 0
		if err := add(q, nil); err != nil {
			return a, err
		}
		return a, add(cloneBrowserTCP(tcp), tcp.Payload)
	case 23:
		a.Operation = "RECEIVER_NINE_BAD_ACK_SYN_ACKS_THEN_GENUINE"
		q.Ack += 100000
		for n := 0; n < 9; n++ {
			if err := add(q, nil); err != nil {
				return a, err
			}
		}
		return a, add(cloneBrowserTCP(tcp), tcp.Payload)
	}
	return a, nil
}

// Preserve the actual negotiated timestamp/MSS values and unrelated options.
// An absent timestamp is a runtime requirement, never invented peer evidence.
func receiverTimestampLayout(options []layers.TCPOption, style int) ([]layers.TCPOption, error) {
	var timestamp, mss *layers.TCPOption
	remaining := []layers.TCPOption{}
	for _, option := range options {
		if option.OptionType == layers.TCPOptionKindEndList {
			break
		}
		copy := option
		switch option.OptionType {
		case layers.TCPOptionKindTimestamps:
			if len(option.OptionData) != 8 || timestamp != nil {
				return nil, fmt.Errorf("receiver timestamp variant requires one valid timestamp in the genuine SYN/ACK")
			}
			timestamp = &copy
		case layers.TCPOptionKindMSS:
			mss = &copy
		case layers.TCPOptionKindNop:
		default:
			remaining = append(remaining, option)
		}
	}
	if timestamp == nil || mss == nil {
		return nil, fmt.Errorf("receiver option-order variant requires actual timestamp and MSS options")
	}
	nop := layers.TCPOption{OptionType: layers.TCPOptionKindNop}
	var ordered []layers.TCPOption
	switch style {
	case 0:
		ordered = []layers.TCPOption{nop, nop, *timestamp, *mss}
	case 1:
		ordered = []layers.TCPOption{*mss, nop, *timestamp, nop}
	case 2:
		ordered = []layers.TCPOption{*timestamp, *mss, nop, nop}
	default:
		timestamp.OptionLength = 11
		timestamp.OptionData = append(append([]byte(nil), timestamp.OptionData...), 0)
		ordered = []layers.TCPOption{*timestamp, *mss}
	}
	return append(ordered, remaining...), nil
}
