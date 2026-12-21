# Shared HTTP engine

The engine is `internal/protocol/httpengine`. It analyzes an already reconstructed directional byte stream and preserves the supplied bytes. It never follows an absolute URI or contacts an artifact hostname.

The API is `Analyze(input []byte, profile string) differential.Result`, `Profiles()`, and `Case(methodID, variant)`. `Adapter` implements the shared context-aware parser interface. Native methods 24–28 and the reference comparison all use this subsystem.

| Profile | Implementation | Interpretation |
|---|---|---|
| `strict` | MedoDPI native bounded parser v1 | HTTP/1.0 and HTTP/1.1; CRLF, token/header validation, unique Host, CL/TE rejection, identical duplicate CL allowed, bounded chunk decoding |
| `reference` | Installed Go `net/http.ReadRequest` / `ReadResponse` | An independent actual parser, including its normalization and limitations |
| `experimental-cl` | Explicit MedoDPI model v1 | First Host, LF tolerance, Content-Length preference over Transfer-Encoding |
| `experimental-te` | Explicit MedoDPI model v1 | First Host, LF tolerance, Transfer-Encoding preference |

An experimental profile is not a replica of a real proxy, ISP, or commercial DPI implementation. `experimental` aliases `experimental-cl` for callers requesting the generic model.

Reports include message/header/body boundaries, start line, version, request target, absolute-URI authority, raw Host interpretation, selected Host, duplicate headers, persistence, framing, decoded body length and SHA-256, parser errors and unconsumed bytes. `Normalized` contains the comparable semantic representation. Original `Fields` preserve implementation-specific observations. The comparator does not count parser identity or header presentation offsets as protocol divergence.

HTTP/2 cleartext parsing recognizes the client connection preface, SETTINGS and frame boundaries, DATA, HEADERS, CONTINUATION, PRIORITY, RST_STREAM, PUSH_PROMISE, PING, GOAWAY and WINDOW_UPDATE metadata. HEADERS/PUSH_PROMISE blocks are reconstructed and decoded with the existing `golang.org/x/net/http2/hpack` dependency. Header ordering, pseudo-header roles and required request fields, forbidden connection headers, frame sizes and padding are checked. h2c upgrade requests are identified in HTTP/1.x; a request alone does not establish that the server accepted the upgrade.

Limits: 1 MiB input, 64 HTTP/1 messages, 256 headers/message, 64 KiB header block, 8,192 chunks, 512 HTTP/2 frames, 8 KiB HPACK name/value and 64 KiB decoded header list. All bounds failures are explicit errors. Large observed HTTP/2 frames warn when the peer's negotiated SETTINGS are unavailable.

Response bodies delimited by connection close use the supplied observation boundary. This does not prove that the real peer closed. Response-to-HEAD and successful CONNECT transition semantics require request/response context not present in this directional parser. HTTP/2 connection/stream flow control and full application endpoint behavior are outside the frame decoder. HPACK decoding and frame validity do not prove a completed request.

| Entry | Default artifact | Control (`variant=1`) | Validated observation |
|---|---|---|---|
| 24 | Conflicting CL/TE framing | Unambiguous four-byte body | Strict rejection, model boundary divergence, Go parser and actual isolated Go server request boundaries |
| 25 | Absolute URI versus Host disagreement | Matching authority and Host | Exact authority interpretation difference; actual Go local server uses URI authority |
| 26 | HTTP/1.0 absolute URI versus Host | Ordinary HTTP/1.0 request | Version/persistence and authority comparison; actual Go local server observation |
| 27 | h2c preface, SETTINGS and HPACK HEADERS | HTTP/1.1 h2c Upgrade request | Frame/HPACK validation and upgrade recognition; no h2c endpoint-completion claim |
| 28 | Bare LF delimiters | CRLF baseline | Strict rejection versus reference/experimental behavior; actual isolated Go server accepted the tested LF form |

Validation executed: package unit/integration tests pass, including the actual loopback Go HTTP test server. HTTP fuzzing passed 725,649 executions in the first 15-second run and 508,215 executions in a subsequent 10-second run after parser strictness improvements. The fuzz harness caps inputs at 64 KiB; the public engine has a separate 1 MiB limit. These runs establish a reproducible exercised sample, not the absence of all possible bugs.

References for protocol structure: RFC 9110, RFC 9112, RFC 9113, RFC 7541. No country-specific effectiveness claim is derived from these tests.


A real Method 27 h2c endpoint adapter is implemented in `internal/experiment/local_h2.go`. It uses the installed Go 1.26 standard-library `net/http.Server` with `Protocols.UnencryptedHTTP2`, binds only `127.0.0.1:0`, submits the unchanged candidate frames and verifies the actual response with the shared HTTP/2/HPACK engine. A protocol-specific valid h2c baseline is generated separately from the HTTP/1 upgrade control. The default candidate completes the actual loopback application request, including expected body hash, authority and path. Malformed or incomplete candidates are recorded as rejection/failure; an upgrade request alone does not count as a completed h2c exchange. Context cancellation closes listeners and sockets, and repeated tests verify goroutine release. No ISP-facing traffic is generated.
