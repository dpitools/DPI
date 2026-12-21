package quicengine

import (
	"encoding/binary"
	"fmt"
)

const (
	Version1         uint32 = 1
	Version2         uint32 = 0x6b3343cf
	MaxDatagramBytes        = 65535
	MaxCryptoBytes          = 1 << 20
	MaxFrames               = 4096
)

type Header struct {
	Offset, Length                           int
	Long                                     bool
	Version                                  uint32
	Type, DestinationCID, SourceCID          string
	TokenLength                              uint64
	PacketNumber                             *uint64
	PacketNumberLength                       int
	Authenticated                            bool
	ProtectedHeaderHex, UnprotectedHeaderHex string
	ReservedBits                             *uint8
	pnOffset, end                            int
}

// ReadVarint decodes the QUIC variable-length integer without reading beyond b.
func ReadVarint(b []byte) (uint64, int, error) {
	if len(b) == 0 {
		return 0, 0, fmt.Errorf("truncated QUIC variable-length integer")
	}
	n := 1 << uint(b[0]>>6)
	if len(b) < n {
		return 0, 0, fmt.Errorf("truncated %d-byte QUIC integer", n)
	}
	v := uint64(b[0] & 0x3f)
	for _, x := range b[1:n] {
		v = v<<8 | uint64(x)
	}
	return v, n, nil
}
func AppendVarint(b []byte, v uint64) ([]byte, error) {
	switch {
	case v < 1<<6:
		return append(b, byte(v)), nil
	case v < 1<<14:
		return append(b, byte(v>>8)|0x40, byte(v)), nil
	case v < 1<<30:
		return append(b, byte(v>>24)|0x80, byte(v>>16), byte(v>>8), byte(v)), nil
	case v < 1<<62:
		return append(b, byte(v>>56)|0xc0, byte(v>>48), byte(v>>40), byte(v>>32), byte(v>>24), byte(v>>16), byte(v>>8), byte(v)), nil
	default:
		return nil, fmt.Errorf("QUIC integer exceeds 62 bits")
	}
}
func appendVar(b []byte, v uint64) []byte { out, _ := AppendVarint(b, v); return out }
func takeVar(b []byte, pos *int) (uint64, error) {
	if *pos < 0 || *pos > len(b) {
		return 0, fmt.Errorf("invalid QUIC field offset")
	}
	v, n, e := ReadVarint(b[*pos:])
	if e != nil {
		return 0, e
	}
	*pos += n
	return v, nil
}

// ParseHeader observes visible header fields without claiming authentication or
// decrypting encrypted payloads. Short-header CID length requires known context.
func ParseHeader(b []byte, shortCIDLength int) (Header, error) { return parseHeader(b, shortCIDLength) }
func parseHeader(b []byte, shortCIDLength int) (Header, error) {
	h := Header{Length: len(b), end: len(b)}
	if len(b) == 0 {
		return h, fmt.Errorf("empty QUIC datagram")
	}
	h.Long = b[0]&0x80 != 0
	if !h.Long {
		h.Type = "Short header (encrypted application data)"
		if b[0]&0x40 == 0 {
			return h, fmt.Errorf("QUIC fixed bit is unset")
		}
		if shortCIDLength < 0 || shortCIDLength > 20 || len(b) < 1+shortCIDLength {
			return h, fmt.Errorf("invalid short-header connection-ID length")
		}
		if shortCIDLength > 0 {
			h.DestinationCID = hexString(b[1 : 1+shortCIDLength])
		}
		return h, nil
	}
	if len(b) < 7 {
		return h, fmt.Errorf("truncated QUIC long header")
	}
	h.Version = binary.BigEndian.Uint32(b[1:5])
	pos := 5
	dc := int(b[pos])
	pos++
	if dc > 20 || dc > len(b)-pos {
		return h, fmt.Errorf("invalid destination connection-ID length")
	}
	h.DestinationCID = hexString(b[pos : pos+dc])
	pos += dc
	if pos >= len(b) {
		return h, fmt.Errorf("missing source connection-ID length")
	}
	sc := int(b[pos])
	pos++
	if sc > 20 || sc > len(b)-pos {
		return h, fmt.Errorf("invalid source connection-ID length")
	}
	h.SourceCID = hexString(b[pos : pos+sc])
	pos += sc
	if h.Version == 0 {
		h.Type = "Version Negotiation"
		if len(b)-pos < 4 || (len(b)-pos)%4 != 0 {
			return h, fmt.Errorf("invalid version-negotiation list")
		}
		return h, nil
	}
	if b[0]&0x40 == 0 {
		return h, fmt.Errorf("QUIC fixed bit is unset")
	}
	if h.Version != Version1 && h.Version != Version2 {
		h.Type = "Unsupported version"
		return h, nil
	}
	packetType := (b[0] >> 4) & 3
	if h.Version == Version2 {
		packetType = (packetType + 3) % 4
	}
	switch packetType {
	case 0:
		h.Type = "Initial"
	case 1:
		h.Type = "0-RTT"
	case 2:
		h.Type = "Handshake"
	case 3:
		h.Type = "Retry"
	}
	if h.Type == "Retry" {
		if len(b)-pos < 16 {
			return h, fmt.Errorf("truncated Retry integrity tag")
		}
		h.TokenLength = uint64(len(b) - pos - 16)
		return h, nil
	}
	if h.Type == "Initial" {
		token, e := takeVar(b, &pos)
		if e != nil {
			return h, e
		}
		if token > uint64(len(b)-pos) {
			return h, fmt.Errorf("truncated Initial token")
		}
		h.TokenLength = token
		pos += int(token)
	}
	size, e := takeVar(b, &pos)
	if e != nil {
		return h, e
	}
	if size < 17 || size > uint64(len(b)-pos) {
		return h, fmt.Errorf("invalid QUIC packet length")
	}
	h.pnOffset = pos
	h.ProtectedHeaderHex = hexString(b[:pos])
	h.end = pos + int(size)
	h.Length = h.end
	return h, nil
}
