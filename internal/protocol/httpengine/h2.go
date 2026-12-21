package httpengine

import (
	"encoding/binary"
	"fmt"
	"medodpi/internal/protocol/differential"
	"strings"

	"golang.org/x/net/http2/hpack"
)

const h2Preface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

type H2Frame struct {
	Start, End, Length int
	Type               string
	Flags              uint8
	StreamID           uint32
	Fields             map[string]any
}

func analyzeH2(input []byte, r Report) Report {
	r.Protocol = "HTTP/2"
	r.Implementation = "MedoDPI bounded h2c frame decoder + x/net/http2/hpack"
	r.Warnings = append(r.Warnings, "Cleartext framing observation; no endpoint handshake or request acceptance is inferred")
	frames := []H2Frame{}
	pos := len(h2Preface)
	pendingStream := uint32(0)
	pending := []byte{}
	pendingKind := ""
	pendingEndStream := false
	headerStart := 0
	decoder := hpack.NewDecoder(4096, func(hpack.HeaderField) {})
	decoder.SetMaxStringLength(8192)
	headerBlocks := []map[string]any{}
	streamHeaders := map[uint32]bool{}
	closedDirection := map[uint32]bool{}
	names := map[byte]string{0: "DATA", 1: "HEADERS", 2: "PRIORITY", 3: "RST_STREAM", 4: "SETTINGS", 5: "PUSH_PROMISE", 6: "PING", 7: "GOAWAY", 8: "WINDOW_UPDATE", 9: "CONTINUATION"}
	for pos < len(input) && len(frames) < 512 {
		if len(input)-pos < 9 {
			r.Error(pos, "incomplete HTTP/2 frame header")
			break
		}
		n := int(input[pos])<<16 | int(input[pos+1])<<8 | int(input[pos+2])
		kind, flags := input[pos+3], input[pos+4]
		stream := binary.BigEndian.Uint32(input[pos+5:pos+9]) & 0x7fffffff
		if n > len(input)-pos-9 {
			r.Error(pos, "HTTP/2 frame payload incomplete")
			break
		}
		if n > 16384 {
			r.Warnings = append(r.Warnings, "Frame exceeds default 16384-byte maximum; peer SETTINGS negotiation is not present in this directional stream")
		}
		end := pos + 9 + n
		payload := input[pos+9 : end]
		frame := H2Frame{Start: pos, End: end, Length: n, Type: names[kind], Flags: flags, StreamID: stream, Fields: map[string]any{}}
		if frame.Type == "" {
			frame.Type = fmt.Sprintf("UNKNOWN_%d", kind)
		}
		if len(frames) == 0 && (kind != 4 || flags&1 != 0) {
			r.Error(pos, "client HTTP/2 preface must be followed by non-ACK SETTINGS")
			break
		}
		if pendingStream != 0 && (kind != 9 || stream != pendingStream) {
			r.Error(pos, "header block interrupted before matching CONTINUATION")
			break
		}
		if (kind == 0 || kind == 1) && closedDirection[stream] {
			r.Error(pos, "DATA or HEADERS after directional END_STREAM or RST_STREAM")
			break
		}
		var problem string
		switch kind {
		case 0:
			if stream == 0 {
				problem = "DATA requires a nonzero stream"
				break
			}
			if !streamHeaders[stream] {
				problem = "DATA before opening HEADERS"
				break
			}
			body := payload
			if flags&8 != 0 {
				if len(body) < 1 || int(body[0]) >= len(body) {
					problem = "invalid DATA padding"
					break
				}
				body = body[1 : len(body)-int(body[0])]
			}
			frame.Fields["DataBytes"] = len(body)
			frame.Fields["EndStream"] = flags&1 != 0
			if flags&1 != 0 {
				closedDirection[stream] = true
			}
		case 1, 5, 9:
			if stream == 0 {
				problem = "header frame requires a nonzero stream"
				break
			}
			block := payload
			if kind == 9 {
				if pendingStream == 0 {
					problem = "unexpected CONTINUATION"
					break
				}
			} else {
				pendingKind = frame.Type
				pendingEndStream = kind == 1 && flags&1 != 0
				headerStart = pos
				pendingStream = stream
				pending = pending[:0]
				if flags&8 != 0 {
					if len(block) < 1 || int(block[0]) >= len(block) {
						problem = "invalid header padding"
						break
					}
					block = block[1 : len(block)-int(block[0])]
				}
				if kind == 1 && flags&32 != 0 {
					if len(block) < 5 {
						problem = "incomplete HEADERS priority"
						break
					}
					dependency := binary.BigEndian.Uint32(block[:4]) & 0x7fffffff
					if dependency == stream {
						problem = "stream depends on itself"
						break
					}
					frame.Fields["Dependency"] = dependency
					frame.Fields["Weight"] = int(block[4]) + 1
					block = block[5:]
				}
				if kind == 5 {
					if len(block) < 4 {
						problem = "incomplete PUSH_PROMISE"
						break
					}
					promise := binary.BigEndian.Uint32(block[:4]) & 0x7fffffff
					if promise == 0 {
						problem = "invalid promised stream"
						break
					}
					frame.Fields["PromisedStream"] = promise
					block = block[4:]
				}
			}
			if len(pending)+len(block) > MaxHeaderBytes {
				problem = "HTTP/2 header block exceeds 64 KiB"
				break
			}
			pending = append(pending, block...)
			if flags&4 != 0 {
				fields := []Header{}
				bytesCount := 0
				tooLarge := false
				decoder.SetEmitFunc(func(h hpack.HeaderField) {
					bytesCount += len(h.Name) + len(h.Value)
					if len(fields) < MaxHeaders && bytesCount <= MaxHeaderBytes {
						fields = append(fields, Header{h.Name, h.Value, -1})
					} else {
						tooLarge = true
					}
				})
				_, err := decoder.Write(pending)
				if err == nil {
					err = decoder.Close()
				}
				if err != nil {
					problem = "invalid HPACK header block: " + err.Error()
					break
				}
				if tooLarge {
					problem = "decoded HTTP/2 header list exceeds bound"
					break
				}
				trailers := streamHeaders[stream]
				if pendingKind == "HEADERS" && trailers && !pendingEndStream {
					problem = "HTTP/2 trailers require END_STREAM"
					break
				}
				if err = validateH2Headers(fields, trailers); err != nil {
					problem = err.Error()
					break
				}
				streamHeaders[stream] = true
				headerBlocks = append(headerBlocks, map[string]any{"StreamID": stream, "Kind": pendingKind, "Start": headerStart, "End": end, "Headers": fields})
				frame.Fields["Headers"] = fields
				if pendingEndStream {
					closedDirection[stream] = true
				}
				pendingStream = 0
				pending = nil
			}
		case 2:
			if stream == 0 || n != 5 {
				problem = "invalid PRIORITY frame"
				break
			}
			dependency := binary.BigEndian.Uint32(payload[:4]) & 0x7fffffff
			if dependency == stream {
				problem = "stream depends on itself"
				break
			}
			frame.Fields["Dependency"] = dependency
			frame.Fields["Weight"] = int(payload[4]) + 1
		case 3:
			if stream == 0 || n != 4 {
				problem = "invalid RST_STREAM frame"
				break
			}
			frame.Fields["ErrorCode"] = binary.BigEndian.Uint32(payload)
			closedDirection[stream] = true
		case 4:
			if stream != 0 || n%6 != 0 || flags&1 != 0 && n != 0 {
				problem = "invalid SETTINGS frame"
				break
			}
			settings := []map[string]any{}
			for at := 0; at < n; at += 6 {
				id, value := binary.BigEndian.Uint16(payload[at:]), binary.BigEndian.Uint32(payload[at+2:])
				if id == 2 && value > 1 || id == 4 && value > 0x7fffffff || id == 5 && (value < 16384 || value > 16777215) {
					problem = "invalid SETTINGS value"
					break
				}
				settings = append(settings, map[string]any{"ID": id, "Value": value})
			}
			frame.Fields["Settings"] = settings
		case 6:
			if stream != 0 || n != 8 {
				problem = "invalid PING frame"
				break
			}
		case 7:
			if stream != 0 || n < 8 {
				problem = "invalid GOAWAY frame"
				break
			}
			frame.Fields["LastStream"] = binary.BigEndian.Uint32(payload) & 0x7fffffff
			frame.Fields["ErrorCode"] = binary.BigEndian.Uint32(payload[4:])
		case 8:
			if n != 4 {
				problem = "invalid WINDOW_UPDATE length"
				break
			}
			increment := binary.BigEndian.Uint32(payload) & 0x7fffffff
			if increment == 0 {
				problem = "zero WINDOW_UPDATE increment"
				break
			}
			frame.Fields["Increment"] = increment
		default:
			r.Warnings = append(r.Warnings, "Unknown HTTP/2 frame ignored according to extensibility rules")
		}
		if problem != "" {
			r.Error(pos, problem)
			break
		}
		frames = append(frames, frame)
		r.Boundaries = append(r.Boundaries, differential.Boundary{Kind: "HTTP/2 " + frame.Type, Start: pos, End: end})
		pos = end
	}
	if len(frames) == 0 && len(r.Errors) == 0 {
		r.Error(pos, "HTTP/2 SETTINGS frame is missing")
	}
	if pendingStream != 0 {
		r.Error(pos, "incomplete HTTP/2 header block")
	}
	if len(frames) == 512 && pos < len(input) {
		r.Error(pos, "HTTP/2 frame count exceeds bound")
	}
	r.Fields["Frames"] = frames
	r.Fields["HeaderBlocks"] = headerBlocks
	r.Normalized = map[string]any{"Frames": frames, "HeaderBlocks": headerBlocks}
	r.Finish(pos, len(input))
	return r
}
func validateH2Headers(headers []Header, trailers bool) error {
	method := ""
	regular := false
	seen := map[string]bool{}
	for _, h := range headers {
		if h.Name == "" || h.Name != strings.ToLower(h.Name) {
			return fmt.Errorf("HTTP/2 header names must be lowercase")
		}
		pseudo := strings.HasPrefix(h.Name, ":")
		if pseudo {
			if trailers {
				return fmt.Errorf("HTTP/2 trailers cannot contain pseudo-headers")
			}
			if h.Name == ":method" {
				method = h.Value
			}
			if regular || seen[h.Name] {
				return fmt.Errorf("HTTP/2 pseudo-header repeated or after regular fields")
			}
			switch h.Name {
			case ":method", ":scheme", ":authority", ":path", ":status":
			default:
				return fmt.Errorf("unknown HTTP/2 pseudo-header")
			}
			seen[h.Name] = true
		} else {
			regular = true
			if !token(h.Name) {
				return fmt.Errorf("invalid HTTP/2 header name")
			}
		}
		switch h.Name {
		case "connection", "proxy-connection", "keep-alive", "transfer-encoding", "upgrade":
			return fmt.Errorf("HTTP/2 connection-specific header forbidden")
		case "te":
			if h.Value != "trailers" {
				return fmt.Errorf("HTTP/2 TE must be trailers")
			}
		}
		if strings.ContainsAny(h.Value, "\r\n\x00") {
			return fmt.Errorf("invalid HTTP/2 header value")
		}
	}
	if seen[":status"] && (seen[":method"] || seen[":path"] || seen[":scheme"]) {
		return fmt.Errorf("mixed request and response pseudo-headers")
	}
	if !trailers {
		if seen[":status"] {
			for _, h := range headers {
				if h.Name == ":status" {
					if len(h.Value) != 3 || h.Value[0] < '1' || h.Value[0] > '9' || h.Value[1] < '0' || h.Value[1] > '9' || h.Value[2] < '0' || h.Value[2] > '9' {
						return fmt.Errorf("invalid HTTP/2 status pseudo-header")
					}
				}
			}
		} else {
			if !seen[":method"] || method == "" {
				return fmt.Errorf("HTTP/2 request method pseudo-header is missing")
			}
			if method == "CONNECT" {
				if !seen[":authority"] || seen[":scheme"] || seen[":path"] {
					return fmt.Errorf("invalid HTTP/2 CONNECT pseudo-headers")
				}
			} else if !seen[":scheme"] || !seen[":path"] {
				return fmt.Errorf("HTTP/2 request scheme/path pseudo-header is missing")
			}
		}
	}
	return nil
}
