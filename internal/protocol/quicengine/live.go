package quicengine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"

	"medodpi/internal/packet"
)

// MutateClientInitial derives a conformance probe from the actual transport's
// authenticated first Initial. Keys, packet number, IDs and TLS random/keyshare
// come from that connection; fixture keys and sequence numbers are never used.
func MutateClientInitial(input []byte, method, variant int) ([]byte, error) {
	if len(input) < 1200 || len(input) > 65507 {
		return nil, fmt.Errorf("live client Initial requires a UDP datagram of 1200 through 65507 bytes")
	}
	h, err := parseHeader(input, 0)
	if err != nil || h.Type != "Initial" || h.Version != Version1 {
		return nil, fmt.Errorf("requires a complete live QUICv1 client Initial")
	}
	keys, err := deriveKeys(decodeHex(h.DestinationCID), false)
	if err != nil {
		return nil, err
	}
	plain, pn, _, err := unprotect(input, &h, keys, 0)
	if err != nil {
		return nil, err
	}
	frames, err := ParseFrames(plain)
	if err != nil {
		return nil, err
	}
	if method == 46 {
		if variant == 2 || variant == 9 {
			return nil, fmt.Errorf("browser QUIC packet splitting requires transport-owned packet numbers")
		}
		var changed []byte
		transformed := false
		for _, f := range frames {
			// Rebuild padding after changing frame sizes so a small CRYPTO
			// split does not grow an already full browser UDP datagram.
			if f.Type == 0 {
				continue
			}
			if f.Type != 6 || transformed {
				changed = append(changed, plain[f.Offset:f.Offset+f.Length]...)
				continue
			}
			if len(f.data) < 16 {
				changed = append(changed, plain[f.Offset:f.Offset+f.Length]...)
				continue
			}
			mid := len(f.data) / 2
			first, _ := CryptoFrame(f.DataOffset, f.data[:mid])
			second, _ := CryptoFrame(f.DataOffset+uint64(mid), f.data[mid:])
			switch variant {
			case 0:
				changed = append(append(changed, first...), second...)
			case 1:
				changed = append(changed, plain[f.Offset:f.Offset+f.Length]...)
			case 3:
				changed = append(append(changed, second...), first...)
			case 4:
				tail, _ := CryptoFrame(f.DataOffset+uint64(mid+1), f.data[mid+1:])
				changed = append(append(changed, first...), tail...)
			case 5, 6:
				tail := append([]byte(nil), f.data[mid-8:]...)
				if variant == 6 {
					tail[0] ^= 1
				}
				last, _ := CryptoFrame(f.DataOffset+uint64(mid-8), tail)
				changed = append(append(changed, first...), last...)
			case 7:
				changed = append(changed, first...)
			case 8:
				changed = appendVar(appendVar(append(changed, 6), f.DataOffset), 60000)
				changed = append(changed, f.data[:mid]...)
			case 10:
				changed = append(append(append(changed, first...), first...), second...)
			default:
				return nil, fmt.Errorf("browser QUIC packet splitting requires transport-owned packet numbers")
			}
			transformed = true
		}
		if !transformed {
			return nil, fmt.Errorf("Initial has no CRYPTO range large enough for selected operation")
		}
		return rebuildLiveInitial(input, h, pn, changed, 0)
	}
	var hello, other []byte
	var base uint64
	haveCrypto := false
	sort.SliceStable(frames, func(i, j int) bool {
		if frames[i].Type == 6 && frames[j].Type == 6 {
			return frames[i].DataOffset < frames[j].DataOffset
		}
		return frames[i].Type == 6 && frames[j].Type != 6
	})
	for _, f := range frames {
		if f.Type == 6 {
			if !haveCrypto {
				base = f.DataOffset
				haveCrypto = true
			}
			if f.DataOffset < base || f.DataOffset-base > uint64(len(hello)) {
				return nil, fmt.Errorf("first Initial CRYPTO ranges are noncontiguous")
			}
			start := int(f.DataOffset - base)
			overlap := min(len(hello)-start, len(f.data))
			if !bytes.Equal(hello[start:start+overlap], f.data[:overlap]) {
				return nil, fmt.Errorf("original Initial CRYPTO overlaps conflict")
			}
			if start+len(f.data) > len(hello) {
				hello = append(hello, f.data[overlap:]...)
			}
		} else if f.Type != 0 {
			other = append(other, plain[f.Offset:f.Offset+f.Length]...)
		}
	}
	if len(hello) < 16 {
		return nil, fmt.Errorf("Initial requires a bounded CRYPTO range")
	}
	complete := base == 0 && hello[0] == 1 && int(hello[1])<<16|int(hello[2])<<8|int(hello[3]) == len(hello)-4
	if (method == 34 || method == 33 && variant != 2) && !complete {
		return nil, fmt.Errorf("this operation requires the complete ClientHello in one Initial packet; multi-datagram transcript changes need browser transport cooperation")
	}
	crypto, _ := CryptoFrame(base, hello)
	var changed []byte
	bits := byte(0)
	switch method {
	case 31:
		// ACKing an unsent packet is deliberately a protocol-conformance error.
		ack := []byte{2, 0, 0, 0, 0}
		if variant == 2 {
			ack[4] = 1
		}
		if variant == 1 {
			changed = append(crypto, ack...)
		} else {
			changed = append(ack, crypto...)
		}
	case 32:
		offset := uint64(4096)
		if variant == 1 {
			offset = 32
		}
		if variant == 2 {
			offset = MaxCryptoBytes + 1
		}
		decoy, _ := CryptoFrame(offset, []byte("CONTROLLED_CRYPTO_RANGE"))
		changed = append(decoy, crypto...)
	case 33:
		second := append([]byte(nil), hello...)
		if variant == 2 {
			changed = append(crypto, crypto...)
		} else if variant == 1 {
			changed, _ = CryptoFrame(0, append(hello, second...))
		} else {
			next, _ := CryptoFrame(uint64(len(hello)), second)
			changed = append(crypto, next...)
		}
	case 34:
		_, e := packet.ParseClientHello(hello[4:], 4)
		if e != nil {
			return nil, e
		}
		host := []byte("xn--bcher-kva.example")
		if variant == 1 {
			host = []byte("xn--.example")
		}
		if variant == 2 {
			host = []byte("BÜCHER.example")
		}
		// Replace the SNI extension while preserving every other actual extension.
		replaced := false
		// Locate extension vector using the standard ClientHello variable fields.
		pos := 38
		if pos >= len(hello) {
			return nil, fmt.Errorf("truncated ClientHello")
		}
		pos += 1 + int(hello[pos])
		if pos+2 > len(hello) {
			return nil, fmt.Errorf("truncated cipher suites")
		}
		pos += 2 + int(binary.BigEndian.Uint16(hello[pos:]))
		if pos >= len(hello) {
			return nil, fmt.Errorf("truncated compression")
		}
		pos += 1 + int(hello[pos])
		vector := pos
		if pos+2 > len(hello) {
			return nil, fmt.Errorf("missing extension vector")
		}
		pos += 2
		for pos+4 <= len(hello) {
			kind := binary.BigEndian.Uint16(hello[pos:])
			n := int(binary.BigEndian.Uint16(hello[pos+2:]))
			if pos+4+n > len(hello) {
				return nil, fmt.Errorf("truncated extension")
			}
			if kind == 0 {
				data := []byte{0, byte(3 + len(host)), 0, byte(len(host) >> 8), byte(len(host))}
				data = append(data, host...)
				replacement := []byte{0, 0, byte(len(data) >> 8), byte(len(data))}
				replacement = append(replacement, data...)
				hello = append(append(append([]byte(nil), hello[:pos]...), replacement...), hello[pos+4+n:]...)
				binary.BigEndian.PutUint16(hello[vector:], uint16(len(hello)-vector-2))
				length := len(hello) - 4
				hello[1] = byte(length >> 16)
				hello[2] = byte(length >> 8)
				hello[3] = byte(length)
				replaced = true
				break
			}
			pos += 4 + n
		}
		if !replaced {
			return nil, fmt.Errorf("live ClientHello has no SNI")
		}
		changed, _ = CryptoFrame(0, hello)
	case 45:
		for _, f := range frames {
			if f.Type != 0 {
				changed = append(changed, plain[f.Offset:f.Offset+f.Length]...)
			}
		}
		other = nil
		if variant == 0 {
			bits = 4
		}
		if variant == 2 {
			bits = 8
		}
		if variant == 3 {
			bits = 12
		}
	default:
		return nil, fmt.Errorf("no live QUIC mutation for method %d", method)
	}
	changed = append(changed, other...)
	out, err := rebuildLiveInitial(input, h, pn, changed, bits)
	if err != nil {
		return nil, err
	}
	if method == 45 {
		switch variant {
		case 4:
			out = out[:20]
		case 5:
			binary.BigEndian.PutUint32(out[1:5], 0xfaceb00c)
		case 6:
			out[0] ^= 4
		case 7:
			out[5] = 255
		}
	}
	return out, nil
}

// Preserve the browser's token, packet number encoding and coalesced packets.
// Padding is recalculated after frame edits instead of retaining a full block
// of old padding and needlessly growing every transformed UDP datagram.
func rebuildLiveInitial(input []byte, h Header, pn uint64, plaintext []byte, reserved byte) ([]byte, error) {
	header := decodeHex(h.UnprotectedHeaderHex)
	pnLength := len(header) - h.pnOffset
	if pnLength < 1 || pnLength > 4 {
		return nil, fmt.Errorf("authenticated browser packet number is missing")
	}
	dcid, scid := decodeHex(h.DestinationCID), decodeHex(h.SourceCID)
	tokenOffset := 7 + len(dcid) + len(scid)
	_, tokenLengthBytes, err := ReadVarint(input[tokenOffset:])
	if err != nil {
		return nil, err
	}
	tokenEnd := tokenOffset + tokenLengthBytes + int(h.TokenLength)
	prefix := append([]byte(nil), header[:tokenEnd]...)
	prefix[0] = 0xc0 | byte(pnLength-1) | reserved&0x0c
	payload := append([]byte(nil), plaintext...)
	// Keep the original packet size when the edited frames fit in its padding.
	minimum := max(h.Length, 1200-(len(input)-h.Length))
	for {
		size := len(payload) + pnLength + 16
		length, err := AppendVarint(nil, uint64(size))
		if err != nil {
			return nil, err
		}
		total := len(prefix) + len(length) + size
		if total+len(input)-h.Length > 65507 {
			return nil, fmt.Errorf("transformed Initial exceeds the UDP datagram limit")
		}
		if total < minimum {
			payload = append(payload, make([]byte, minimum-total)...)
			continue
		}
		prefix = append(prefix, length...)
		pnOffset := len(prefix)
		prefix = append(prefix, header[h.pnOffset:]...)
		keys, err := deriveKeys(dcid, false)
		if err != nil {
			return nil, err
		}
		out := protectInitialPacket(prefix, pnOffset, pn, payload, keys)
		return append(out, input[h.Length:]...), nil
	}
}
