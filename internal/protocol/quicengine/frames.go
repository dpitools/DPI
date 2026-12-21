package quicengine

import (
	"encoding/hex"
	"fmt"
)

type NumberRange struct{ Start, End uint64 }
type Frame struct {
	Type                             uint64
	Name                             string
	Offset, Length, PacketIndex      int
	StreamID, DataOffset, DataLength uint64
	FIN                              bool
	LargestAcknowledged, ACKDelay    uint64
	ACKRanges                        []NumberRange `json:",omitempty"`
	ECNCounts                        []uint64      `json:",omitempty"`
	DataHex, Reason, ConnectionID    string        `json:",omitempty"`
	Values                           []uint64      `json:",omitempty"`
	data                             []byte
}

func ParseFrames(b []byte) ([]Frame, error) {
	if len(b) > MaxDatagramBytes {
		return nil, fmt.Errorf("QUIC plaintext exceeds datagram bound")
	}
	frames := []Frame{}
	for pos := 0; pos < len(b); {
		if len(frames) >= MaxFrames {
			return frames, fmt.Errorf("frame count exceeds analysis bound")
		}
		start := pos
		kind, e := takeVar(b, &pos)
		if e != nil {
			return frames, e
		}
		f := Frame{Type: kind, Offset: start}
		read := func() (uint64, error) { return takeVar(b, &pos) }
		vars := func(n int) error {
			for i := 0; i < n; i++ {
				v, e := read()
				if e != nil {
					return e
				}
				f.Values = append(f.Values, v)
			}
			return nil
		}
		data := func(n uint64) error {
			if n > uint64(len(b)-pos) {
				return fmt.Errorf("truncated %s data", f.Name)
			}
			f.DataLength = n
			f.data = append([]byte(nil), b[pos:pos+int(n)]...)
			f.DataHex = hex.EncodeToString(f.data)
			pos += int(n)
			return nil
		}
		switch {
		case kind == 0:
			f.Name = "PADDING"
			for pos < len(b) && b[pos] == 0 {
				pos++
			}
			f.DataLength = uint64(pos - start)
		case kind == 1:
			f.Name = "PING"
		case kind == 2 || kind == 3:
			f.Name = "ACK"
			if kind == 3 {
				f.Name = "ACK_ECN"
			}
			if f.LargestAcknowledged, e = read(); e != nil {
				return frames, e
			}
			if f.ACKDelay, e = read(); e != nil {
				return frames, e
			}
			count, e := read()
			if e != nil {
				return frames, e
			}
			first, e := read()
			if e != nil {
				return frames, e
			}
			if count > 256 {
				return frames, fmt.Errorf("ACK range count exceeds analysis bound")
			}
			if first > f.LargestAcknowledged {
				return frames, fmt.Errorf("ACK range underflows packet number")
			}
			low := f.LargestAcknowledged - first
			f.ACKRanges = append(f.ACKRanges, NumberRange{low, f.LargestAcknowledged})
			for i := uint64(0); i < count; i++ {
				gap, e := read()
				if e != nil {
					return frames, e
				}
				length, e := read()
				if e != nil {
					return frames, e
				}
				if low < 2 || gap > low-2 {
					return frames, fmt.Errorf("ACK gap underflows packet number")
				}
				high := low - gap - 2
				if length > high {
					return frames, fmt.Errorf("ACK range underflows packet number")
				}
				low = high - length
				f.ACKRanges = append(f.ACKRanges, NumberRange{low, high})
			}
			if kind == 3 {
				for i := 0; i < 3; i++ {
					v, e := read()
					if e != nil {
						return frames, e
					}
					f.ECNCounts = append(f.ECNCounts, v)
				}
			}
		case kind == 4:
			f.Name = "RESET_STREAM"
			e = vars(3)
		case kind == 5:
			f.Name = "STOP_SENDING"
			e = vars(2)
		case kind == 6:
			f.Name = "CRYPTO"
			if f.DataOffset, e = read(); e != nil {
				return frames, e
			}
			var n uint64
			if n, e = read(); e != nil {
				return frames, e
			}
			e = data(n)
		case kind == 7:
			f.Name = "NEW_TOKEN"
			var n uint64
			if n, e = read(); e != nil {
				return frames, e
			}
			e = data(n)
		case kind >= 8 && kind <= 15:
			f.Name = "STREAM"
			f.FIN = kind&1 != 0
			if f.StreamID, e = read(); e != nil {
				return frames, e
			}
			if kind&4 != 0 {
				if f.DataOffset, e = read(); e != nil {
					return frames, e
				}
			}
			n := uint64(len(b) - pos)
			if kind&2 != 0 {
				if n, e = read(); e != nil {
					return frames, e
				}
			}
			e = data(n)
		case kind == 0x10 || kind == 0x12 || kind == 0x13 || kind == 0x14 || kind == 0x16 || kind == 0x17 || kind == 0x19:
			names := map[uint64]string{0x10: "MAX_DATA", 0x12: "MAX_STREAMS_BIDI", 0x13: "MAX_STREAMS_UNI", 0x14: "DATA_BLOCKED", 0x16: "STREAMS_BLOCKED_BIDI", 0x17: "STREAMS_BLOCKED_UNI", 0x19: "RETIRE_CONNECTION_ID"}
			f.Name = names[kind]
			e = vars(1)
		case kind == 0x11 || kind == 0x15:
			f.Name = "MAX_STREAM_DATA"
			if kind == 0x15 {
				f.Name = "STREAM_DATA_BLOCKED"
			}
			e = vars(2)
		case kind == 0x18:
			f.Name = "NEW_CONNECTION_ID"
			if e = vars(2); e != nil {
				return frames, e
			}
			if f.Values[1] > f.Values[0] {
				return frames, fmt.Errorf("retire-prior-to exceeds connection-ID sequence")
			}
			if pos >= len(b) {
				return frames, fmt.Errorf("missing NEW_CONNECTION_ID length")
			}
			n := int(b[pos])
			pos++
			if n < 1 || n > 20 || len(b)-pos < n+16 {
				return frames, fmt.Errorf("invalid NEW_CONNECTION_ID length")
			}
			f.ConnectionID = hex.EncodeToString(b[pos : pos+n])
			pos += n + 16
		case kind == 0x1a || kind == 0x1b:
			f.Name = "PATH_CHALLENGE"
			if kind == 0x1b {
				f.Name = "PATH_RESPONSE"
			}
			e = data(8)
		case kind == 0x1c || kind == 0x1d:
			f.Name = "CONNECTION_CLOSE"
			nvars := 1
			if kind == 0x1c {
				nvars = 2
			}
			if e = vars(nvars); e != nil {
				return frames, e
			}
			n, e := read()
			if e != nil {
				return frames, e
			}
			if n > uint64(len(b)-pos) {
				return frames, fmt.Errorf("truncated connection-close reason")
			}
			f.Reason = string(b[pos : pos+int(n)])
			pos += int(n)
		case kind == 0x1e:
			f.Name = "HANDSHAKE_DONE"
		case kind == 0x30 || kind == 0x31:
			f.Name = "DATAGRAM"
			n := uint64(len(b) - pos)
			if kind == 0x31 {
				if n, e = read(); e != nil {
					return frames, e
				}
			}
			e = data(n)
		default:
			return frames, fmt.Errorf("unsupported QUIC frame type 0x%x at plaintext offset %d", kind, start)
		}
		if e != nil {
			return frames, e
		}
		if (kind == 6 || kind >= 8 && kind <= 15) && f.DataLength > (1<<62-1)-f.DataOffset {
			return frames, fmt.Errorf("%s offset plus length exceeds 62-bit stream bound", f.Name)
		}
		if (kind == 0x12 || kind == 0x13 || kind == 0x16 || kind == 0x17) && f.Values[0] > 1<<60 {
			return frames, fmt.Errorf("%s stream count exceeds 2^60", f.Name)
		}
		if kind == 7 && f.DataLength == 0 {
			return frames, fmt.Errorf("NEW_TOKEN token must be nonempty")
		}
		f.Length = pos - start
		frames = append(frames, f)
	}
	return frames, nil
}

// CryptoFrame encodes a plaintext frame. The caller must protect it with a
// QUIC packet AEAD before presenting it as a valid Initial packet.
func CryptoFrame(offset uint64, b []byte) ([]byte, error) {
	if offset >= 1<<62 || len(b) > MaxDatagramBytes || uint64(len(b)) > (1<<62-1)-offset {
		return nil, fmt.Errorf("CRYPTO frame bounds exceeded")
	}
	out := []byte{6}
	out = appendVar(out, offset)
	out = appendVar(out, uint64(len(b)))
	out = append(out, b...)
	return out, nil
}
