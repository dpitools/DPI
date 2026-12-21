package quicengine

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

var initialSalt = []byte{0x38, 0x76, 0x2c, 0xf7, 0xf5, 0x59, 0x34, 0xb3, 0x4d, 0x17, 0x9a, 0xe6, 0xa4, 0xc8, 0x0c, 0xad, 0xcc, 0xbb, 0x7f, 0x0a}

type initialKeys struct{ key, iv, hp []byte }

func hexString(b []byte) string { return hex.EncodeToString(b) }
func extract(salt, input []byte) []byte {
	h := hmac.New(sha256.New, salt)
	h.Write(input)
	return h.Sum(nil)
}
func expand(secret, info []byte, n int) []byte {
	out := make([]byte, 0, n)
	var previous []byte
	for i := byte(1); len(out) < n; i++ {
		h := hmac.New(sha256.New, secret)
		h.Write(previous)
		h.Write(info)
		h.Write([]byte{i})
		previous = h.Sum(nil)
		out = append(out, previous...)
	}
	return out[:n]
}
func label(secret []byte, name string, n int) []byte {
	full := "tls13 " + name
	info := []byte{byte(n >> 8), byte(n), byte(len(full))}
	info = append(info, full...)
	info = append(info, 0)
	return expand(secret, info, n)
}
func deriveKeys(dcid []byte, server bool) (initialKeys, error) {
	if len(dcid) == 0 || len(dcid) > 20 {
		return initialKeys{}, fmt.Errorf("original Initial destination CID must contain 1 through 20 bytes")
	}
	side := "client in"
	if server {
		side = "server in"
	}
	secret := label(extract(initialSalt, dcid), side, 32)
	return initialKeys{label(secret, "quic key", 16), label(secret, "quic iv", 12), label(secret, "quic hp", 16)}, nil
}

// ReconstructPacketNumber implements RFC 9000 Appendix A.3. expected is the
// next expected packet number, not the largest received number.
func ReconstructPacketNumber(truncated uint64, pnLength int, expected uint64) (uint64, error) {
	if pnLength < 1 || pnLength > 4 || expected >= 1<<62 {
		return 0, fmt.Errorf("invalid packet-number context")
	}
	bits := uint(pnLength * 8)
	window := uint64(1) << bits
	half := window / 2
	mask := window - 1
	if truncated > mask {
		return 0, fmt.Errorf("truncated packet number exceeds its encoded length")
	}
	candidate := (expected & ^mask) | truncated
	if candidate+half <= expected && candidate < (uint64(1)<<62)-window {
		candidate += window
	} else if candidate > expected+half && candidate >= window {
		candidate -= window
	}
	return candidate, nil
}
func nonce(iv []byte, pn uint64) []byte {
	n := append([]byte(nil), iv...)
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], pn)
	for i := 0; i < 8; i++ {
		n[len(n)-8+i] ^= encoded[i]
	}
	return n
}
func unprotect(b []byte, h *Header, k initialKeys, expected uint64) ([]byte, uint64, int, error) {
	if h.pnOffset < 0 || h.pnOffset+4+16 > h.end {
		return nil, 0, 0, fmt.Errorf("Initial packet is too short for header-protection sample")
	}
	hp, e := aes.NewCipher(k.hp)
	if e != nil {
		return nil, 0, 0, e
	}
	var mask [16]byte
	hp.Encrypt(mask[:], b[h.pnOffset+4:h.pnOffset+20])
	first := b[0] ^ (mask[0] & 0x0f)
	pnLen := int(first&3) + 1
	if h.pnOffset+pnLen+16 > h.end {
		return nil, 0, 0, fmt.Errorf("truncated Initial ciphertext")
	}
	header := append([]byte(nil), b[:h.pnOffset+pnLen]...)
	header[0] = first
	var truncated uint64
	for i := 0; i < pnLen; i++ {
		header[h.pnOffset+i] ^= mask[i+1]
		truncated = truncated<<8 | uint64(header[h.pnOffset+i])
	}
	pn, e := ReconstructPacketNumber(truncated, pnLen, expected)
	if e != nil {
		return nil, 0, 0, e
	}
	block, e := aes.NewCipher(k.key)
	if e != nil {
		return nil, 0, 0, e
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, 0, 0, e
	}
	plaintext, e := aead.Open(nil, nonce(k.iv, pn), b[h.pnOffset+pnLen:h.end], header)
	if e != nil {
		return nil, 0, 0, fmt.Errorf("Initial AEAD authentication failed (wrong DCID/direction/packet number or altered bytes)")
	}
	// RFC 9000 section 17.2: validate reserved bits only after removing
	// protection AND successfully authenticating the packet. Forged header
	// bits must not manufacture an authenticated protocol violation.
	reserved := first & 0x0c
	h.ReservedBits = &reserved
	h.ProtectedHeaderHex = hexString(b[:h.pnOffset+pnLen])
	h.UnprotectedHeaderHex = hexString(header)
	return plaintext, pn, pnLen, nil
}

// BuildInitial creates an authenticated synthetic v1 client Initial datagram.
// This is an offline artifact builder; it opens no sockets and proves no TLS
// endpoint acceptance. Plaintext is padded to the required 1200-byte datagram.
func BuildInitial(dcid, scid []byte, pn uint64, plaintext []byte) ([]byte, error) {
	return BuildInitialDirection(dcid, scid, pn, plaintext, false)
}
func BuildInitialDirection(dcid, scid []byte, pn uint64, plaintext []byte, server bool) ([]byte, error) {
	return buildInitialBits(dcid, scid, pn, plaintext, server, 0)
}
func buildInitialBits(dcid, scid []byte, pn uint64, plaintext []byte, server bool, reserved byte) ([]byte, error) {
	if len(scid) > 20 || pn > 0xffffffff || len(plaintext) > MaxDatagramBytes-128 {
		return nil, fmt.Errorf("synthetic Initial limits exceeded")
	}
	k, e := deriveKeys(dcid, server)
	if e != nil {
		return nil, e
	}
	// Four packet-number bytes avoid ambiguity in independent offline artifacts.
	header := []byte{0xc3 | (reserved & 0x0c), 0, 0, 0, 1, byte(len(dcid))}
	header = append(header, dcid...)
	header = append(header, byte(len(scid)))
	header = append(header, scid...)
	header = append(header, 0)
	payload := append([]byte(nil), plaintext...)
	for {
		length := len(payload) + 4 + 16
		encoded, _ := AppendVarint(nil, uint64(length))
		total := len(header) + len(encoded) + length
		if server || total >= 1200 {
			header = append(header, encoded...)
			break
		}
		payload = append(payload, make([]byte, 1200-total)...)
	}
	pnOffset := len(header)
	var number [4]byte
	binary.BigEndian.PutUint32(number[:], uint32(pn))
	header = append(header, number[:]...)
	return protectInitialPacket(header, pnOffset, pn, payload, k), nil
}

func protectInitialPacket(header []byte, pnOffset int, pn uint64, payload []byte, k initialKeys) []byte {
	block, _ := aes.NewCipher(k.key)
	aead, _ := cipher.NewGCM(block)
	out := append(append([]byte(nil), header...), aead.Seal(nil, nonce(k.iv, pn), payload, header)...)
	hp, _ := aes.NewCipher(k.hp)
	var mask [16]byte
	hp.Encrypt(mask[:], out[pnOffset+4:pnOffset+20])
	out[0] ^= mask[0] & 0x0f
	for i := 0; i < len(header)-pnOffset; i++ {
		out[pnOffset+i] ^= mask[i+1]
	}
	return out
}
