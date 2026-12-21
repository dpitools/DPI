package quicengine

import (
	"crypto/ecdh"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"medodpi/internal/packet"
)

func decodeHex(s string) []byte { b, _ := hex.DecodeString(s); return b }

// Case builds an authenticated synthetic v1 Initial carrying the independently
// numbered research case. It does not transmit the artifact or complete TLS.
func Case(methodID, variant int) ([]byte, error) {
	if variant < 0 || variant > 10 {
		return nil, fmt.Errorf("variant must be 0 through 10")
	}
	hello, e := QUICClientHello("example.test")
	if e != nil {
		return nil, e
	}
	crypto, e := CryptoFrame(0, hello)
	if e != nil {
		return nil, e
	}
	var plaintext []byte
	switch methodID {
	case 31:
		ack := []byte{2, 0, 0, 0, 0} // ACK largest=0, delay=0, no extra ranges, first range=0.
		if variant == 1 {
			plaintext = append(crypto, ack...)
		} else if variant == 2 {
			plaintext = append([]byte{2, 0, 0, 0, 1}, crypto...)
		} else {
			plaintext = append(ack, crypto...)
		}
	case 32:
		offset := uint64(4096)
		if variant == 1 {
			offset = 32
		}
		if variant == 2 {
			offset = MaxCryptoBytes + 1
		}
		decoy, _ := CryptoFrame(offset, []byte("DECOY_CRYPTO_RANGE"))
		plaintext = append(decoy, crypto...)
	case 33:
		if variant == 2 {
			plaintext = append(append([]byte(nil), crypto...), crypto...)
			break
		}
		second, e := QUICClientHello("second.example.test")
		if e != nil {
			return nil, e
		}
		if variant == 1 {
			plaintext, _ = CryptoFrame(0, append(hello, second...))
		} else {
			next, _ := CryptoFrame(uint64(len(hello)), second)
			plaintext = append(crypto, next...)
		}
	case 34:
		host := "xn--bcher-kva.example"
		if variant == 1 {
			host = "xn--.example"
		}
		if variant == 2 {
			host = "BÜCHER.example"
		}
		h, e := QUICClientHello(host)
		if e != nil {
			return nil, e
		}
		plaintext, _ = CryptoFrame(0, h)
	case 45:
		if variant > 7 {
			return nil, fmt.Errorf("method 45 variant must be 0 through 7")
		}
		bits := byte(4)
		if variant == 1 || variant >= 4 {
			bits = 0
		}
		if variant == 2 {
			bits = 8
		}
		if variant == 3 {
			bits = 12
		}
		b, err := buildInitialBits(decodeHex("8394c8f03e515708"), decodeHex("a1a2a3a4a5a6a7a8"), 2, crypto, false, bits)
		if err != nil {
			return nil, err
		}
		switch variant {
		case 4:
			b = b[:20]
		case 5:
			binary.BigEndian.PutUint32(b[1:5], 0xfaceb00c)
		case 6:
			b[0] ^= 4
		case 7:
			b[5] = 255
		}
		return b, nil
	case 46:
		split := len(hello) / 2
		first, _ := CryptoFrame(0, hello[:split])
		second, _ := CryptoFrame(uint64(split), hello[split:])
		switch variant {
		case 0:
			plaintext = append(first, second...)
		case 1:
			plaintext = crypto
		case 2, 9:
			one, err := BuildInitial(decodeHex("8394c8f03e515708"), decodeHex("a1a2a3a4a5a6a7a8"), 2, first)
			if err != nil {
				return nil, err
			}
			two, err := BuildInitial(decodeHex("8394c8f03e515708"), decodeHex("a1a2a3a4a5a6a7a8"), 3, second)
			if err != nil {
				return nil, err
			}
			if variant == 9 {
				return append(two, one...), nil
			}
			return append(one, two...), nil
		case 3:
			plaintext = append(second, first...)
		case 4:
			gap, _ := CryptoFrame(uint64(split+1), hello[split+1:])
			plaintext = append(first, gap...)
		case 5, 6:
			tail := append([]byte(nil), hello[split-8:]...)
			if variant == 6 {
				tail[0] ^= 1
			}
			overlap, _ := CryptoFrame(uint64(split-8), tail)
			plaintext = append(first, overlap...)
		case 7:
			plaintext = first
		case 8:
			// The declared CRYPTO length exceeds even the padded plaintext.
			plaintext = appendVar([]byte{6, 0}, 60000)
			plaintext = append(plaintext, hello[:split]...)
		case 10:
			plaintext = append(append(first, first...), second...)
		default:
			return nil, fmt.Errorf("method 46 variant must be 0 through 10")
		}
	default:
		return nil, fmt.Errorf("method %d has no QUIC Initial artifact; migration requires a real transport adapter", methodID)
	}
	return BuildInitial(decodeHex("8394c8f03e515708"), decodeHex("a1a2a3a4a5a6a7a8"), 2, plaintext)
}

// QUICClientHello extends the shared TLS builder with a TLS1.3 cipher suite,
// X25519 key share, ALPN and QUIC transport parameters. The deterministic key
// is fixture-only. A ClientHello is not a completed TLS or HTTP/3 session.
func QUICClientHello(host string) ([]byte, error) {
	b, e := packet.BuildClientHelloSpecimen([]byte(host), 0)
	if e != nil {
		return nil, e
	}
	hello, e := packet.ParseClientHello(b[4:], 0)
	if e != nil {
		return nil, e
	}
	if hello.SessionIDLength != 0 || len(hello.CipherSuites) != 1 {
		return nil, fmt.Errorf("shared TLS fixture layout changed")
	}
	// The shared fixture has version+random, empty SID, one suite, one null
	// compression method, then its extensions. Validate with the shared parser
	// before modifying that known generated layout.
	if len(b) < 47 {
		return nil, fmt.Errorf("shared ClientHello fixture is truncated")
	}
	b[41], b[42] = 0x13, 0x01
	extensionStart := 47
	if extensionStart > len(b) {
		return nil, fmt.Errorf("shared ClientHello fixture layout changed")
	}
	extra := []byte{}
	add := func(kind uint16, data []byte) {
		extra = append(extra, byte(kind>>8), byte(kind), byte(len(data)>>8), byte(len(data)))
		extra = append(extra, data...)
	}
	add(43, []byte{2, 3, 4})
	add(10, []byte{0, 2, 0, 29})
	add(13, []byte{0, 4, 8, 4, 4, 3})
	private := make([]byte, 32)
	for i := range private {
		private[i] = byte(i + 1)
	}
	key, e := ecdh.X25519().NewPrivateKey(private)
	if e != nil {
		return nil, e
	}
	share := []byte{0, 36, 0, 29, 0, 32}
	share = append(share, key.PublicKey().Bytes()...)
	add(51, share)
	add(16, []byte{0, 3, 2, 'h', '3'})
	tp := []byte{0x0f, 8, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7, 0xa8}
	for _, parameter := range []struct{ id, value uint64 }{{3, 1472}, {4, 1048576}, {5, 65536}, {6, 65536}, {7, 65536}, {8, 4}, {9, 4}, {14, 2}} {
		encoded := appendVar(nil, parameter.value)
		tp = appendVar(tp, parameter.id)
		tp = appendVar(tp, uint64(len(encoded)))
		tp = append(tp, encoded...)
	}
	add(57, tp)
	existing := int(binary.BigEndian.Uint16(b[45:47]))
	if existing != len(b)-extensionStart {
		return nil, fmt.Errorf("shared ClientHello extension layout changed")
	}
	b = append(b, extra...)
	binary.BigEndian.PutUint16(b[45:47], uint16(existing+len(extra)))
	size := len(b) - 4
	b[1], b[2], b[3] = byte(size>>16), byte(size>>8), byte(size)
	if _, e = packet.ParseClientHello(b[4:], 0); e != nil {
		return nil, e
	}
	return b, nil
}
