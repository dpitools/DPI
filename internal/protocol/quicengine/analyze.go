package quicengine

import (
	"crypto/sha256"
	"fmt"
)

type Options struct {
	Profile string
	// Server Initial keys require the original client-chosen destination CID;
	// the server packet's visible DCID is usually a different connection ID.
	OriginalDCID         []byte
	Server               bool
	ExpectedPacketNumber uint64
	ShortDCIDLength      int
}
type Result struct {
	Protocol, Profile, ImplementationVersion, InputSHA256, Evidence string
	Headers                                                         []Header
	Frames                                                          []Frame
	Crypto                                                          CryptoStream
	Handshakes                                                      []Handshake
	Errors, Warnings                                                []string
	Authenticated, Accepted, Complete                               bool
}

func Analyze(input []byte, profile string) Result {
	return AnalyzeWithOptions(input, Options{Profile: profile})
}
func AnalyzeWithOptions(input []byte, opts Options) Result {
	out := Result{Protocol: "QUIC", Profile: opts.Profile, ImplementationVersion: "medodpi-quic-v1/1", Headers: []Header{}, Frames: []Frame{}, Handshakes: []Handshake{}, Errors: []string{}, Warnings: []string{}, Evidence: "Offline protocol analysis. AEAD authentication proves Initial packet integrity under public Initial keys; it proves neither peer identity nor endpoint/TLS/application success. Frame offsets refer to decrypted plaintext; extension offsets refer to the reconstructed CRYPTO stream."}
	hash := sha256.Sum256(input)
	out.InputSHA256 = hexString(hash[:])
	policy := "first-arrival"
	switch opts.Profile {
	case "", "strict", "first-arrival", "reference":
	case "last-arrival":
		policy = "last-arrival"
	default:
		out.Errors = append(out.Errors, "unknown QUIC parser profile")
		return out
	}
	if len(input) == 0 || len(input) > MaxDatagramBytes {
		out.Errors = append(out.Errors, "QUIC datagram must contain 1 through 65535 bytes")
		return out
	}
	expected := opts.ExpectedPacketNumber
	authenticated := 0
	authenticatedBytes := 0
	originalCID := ""
	for offset := 0; offset < len(input); {
		if len(out.Headers) >= 32 {
			out.Errors = append(out.Errors, "coalesced-packet count exceeds analysis bound")
			break
		}
		h, e := parseHeader(input[offset:], opts.ShortDCIDLength)
		h.Offset = offset
		if e != nil {
			out.Headers = append(out.Headers, h)
			out.Errors = append(out.Errors, e.Error())
			break
		}
		if originalCID == "" {
			originalCID = h.DestinationCID
		} else if h.DestinationCID != originalCID {
			out.Errors = append(out.Errors, "coalesced packets have inconsistent destination connection IDs")
			break
		}
		if h.Version != Version1 || h.Type != "Initial" {
			if h.Long && h.Version != 0 && h.Version != Version1 {
				out.Warnings = append(out.Warnings, fmt.Sprintf("version 0x%08x header observed; only QUICv1 Initial decryption is supported", h.Version))
			} else {
				out.Warnings = append(out.Warnings, h.Type+" observed; encrypted payload or Retry integrity is not decoded without its required context")
			}
			out.Headers = append(out.Headers, h)
			offset += h.Length
			if !h.Long || h.Type == "Retry" || h.Version == 0 {
				break
			}
			continue
		}
		dcid := opts.OriginalDCID
		if len(dcid) == 0 {
			if opts.Server {
				out.Headers = append(out.Headers, h)
				out.Errors = append(out.Errors, "server Initial decryption requires OriginalDCID from the client's first Initial")
				break
			}
			dcid = decodeHex(h.DestinationCID)
		}
		keys, e := deriveKeys(dcid, opts.Server)
		if e != nil {
			out.Errors = append(out.Errors, e.Error())
			out.Headers = append(out.Headers, h)
			break
		}
		plaintext, pn, pnLen, e := unprotect(input[offset:], &h, keys, expected)
		if e != nil {
			out.Headers = append(out.Headers, h)
			out.Errors = append(out.Errors, e.Error())
			break
		}
		h.PacketNumber = &pn
		h.PacketNumberLength = pnLen
		h.Authenticated = true
		if h.ReservedBits != nil && *h.ReservedBits != 0 {
			out.Errors = append(out.Errors, "Initial reserved bits are not zero after authenticated header protection removal (PROTOCOL_VIOLATION)")
		}
		authenticated++
		authenticatedBytes += h.Length
		if pn >= expected && pn < (1<<62)-1 {
			expected = pn + 1
		}
		frames, e := ParseFrames(plaintext)
		if e != nil {
			out.Errors = append(out.Errors, e.Error())
		}
		for i := range frames {
			frames[i].PacketIndex = len(out.Headers)
		}
		if len(out.Frames)+len(frames) > MaxFrames {
			frames = frames[:max(0, MaxFrames-len(out.Frames))]
			out.Errors = append(out.Errors, "datagram frame count exceeds analysis bound")
		}
		for _, f := range frames {
			// RFC 9000 section 12.4 restricts frames permitted in Initial packets.
			if f.Type != 0 && f.Type != 1 && f.Type != 2 && f.Type != 3 && f.Type != 6 && f.Type != 0x1c {
				out.Errors = append(out.Errors, fmt.Sprintf("%s is not permitted at Initial encryption level", f.Name))
			}
		}
		out.Headers = append(out.Headers, h)
		out.Frames = append(out.Frames, frames...)
		offset += h.Length
	}
	out.Crypto, out.Handshakes, out.Warnings = cryptoAnalysis(out.Frames, policy, out.Warnings)
	for _, h := range out.Handshakes {
		out.Errors = append(out.Errors, h.Errors...)
	}
	if out.Crypto.ConflictingBytes > 0 {
		if opts.Profile == "strict" || opts.Profile == "reference" || opts.Profile == "" {
			out.Errors = append(out.Errors, "conflicting CRYPTO stream bytes are inconsistent with a single TLS byte stream")
		} else {
			out.Warnings = append(out.Warnings, "experimental overlap policy selected; conflicting CRYPTO bytes do not establish endpoint compatibility")
		}
	}
	out.Authenticated = authenticated > 0 && authenticated == len(out.Headers) && authenticatedBytes == len(input)
	out.Accepted = out.Authenticated && len(out.Errors) == 0
	out.Complete = out.Accepted && out.Crypto.Complete && len(out.Handshakes) > 0
	for _, h := range out.Handshakes {
		if !h.Complete {
			out.Complete = false
		}
	}
	return out
}
func cryptoAnalysis(frames []Frame, policy string, warnings []string) (CryptoStream, []Handshake, []string) {
	stream, handshakes, w := reconstruct(frames, policy)
	warnings = append(warnings, w...)
	return stream, handshakes, warnings
}
