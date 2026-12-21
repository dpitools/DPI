# Live browser, VPN and method status

## December 9 code review and manual-browser workflow

The current source adds a bounded manual HTTP CONNECT proxy for the user's own
Firefox, with authenticated Start/Status/Stop controls, fixed loopback listener,
unchanged-traffic baseline, ordered compatible TLS chains, and per-connection
evidence. See [the operator guide](../../MANUAL_FIREFOX_PROXY.md).

Fixed defects: the VPN launch preflight used a direct-mode interface value that
always failed validation; TUN-only capture missed the browser's loopback leg;
subsequent HTTPS connections silently skipped processing; chains always went
to the local endpoint runner; browser result rendering excluded TLS methods;
system-route sockets were misleadingly described as VPN-free; and automatic
outer-rule removal could race STOP cleanup. The outer Method 3 decoy hostname
is now exposed through the existing API/UI.

Validation: `go test ./...`, `go vet ./...`, race tests for server/experiment/
transport packages, frontend unit tests/build, and local mocked UI checks.
New actual TLS tests verify repeated composed connections through owned HTTP
and SOCKS5 proxies. They do not exercise a VPN or public website. No censorship
effectiveness result or full Firefox/capture integration pass is claimed.

The sections below describe the earlier controlled-browser implementation and
its historical evidence. Current limitations still include incomplete/fragmented
ClientHello input, unsupported raw TCP/TLS compositions, no UDP forwarding or
general inline packet engine, and only Method 3 on the outer VPN transport.

The master specification is **partially implemented**. A real Chromium session has completed the eight-stage pipeline against an application-owned local HTTPS endpoint using method 37 variant 1, with actual original/result captures. Full browser/VPN validation and active support for every method are not complete.

The previous baseline had 57 registered methods, native simulation/offline/local endpoint modes, an authenticated REST/SSE server, capture/flow/protocol engines, provider adapters, and controlled protocol clients. Those services remain the source of registry, capture, storage and execution state.

## Implemented changes

- **Live browser + VPN** workspace: browser/target/provider/proxy/method selection, actual registry variants, authorization, backend stage timeline, DevTools events, path evidence, STOP and JSON/PCAP access.
- Installed Chromium/Chrome discovery and one Chromium CDP integration; installed Firefox is discovered but explicitly requires a separate integration. Browser launches as a normal user in a disposable profile. Capture capabilities are dropped before browser launch. No sandbox-disabling option is used.
- Browser traffic goes through an owned, endpoint-restricted local HTTP CONNECT proxy. TLS stays encrypted. Methods 37 (record-fragment variants 1–3), 38 (record-version variants 0–2), and 39 (SNI-derived record boundaries/control) operate on the actual browser ClientHello. The independent validator preserves handshake transcript bytes and checks method identity and record boundaries.
- Direct dialing or explicit HTTP/SOCKS5 chaining to an existing local VPN proxy, with no direct fallback. The two proxy legs, browser session, run ID, method input hashes and available VPN session ID are correlated. Additional destinations and additional eligible connections are rejected for this bounded experiment.
- Real packet captures precede planning and continue through execution. The result analyzer checks the approved bytes on the recorded outbound tuple, separately from application response and browser events.
- Exactly eight backend stages, independently timed and exposed through existing experiment SSE. Native protocol-agent runs also expose the timeline.
- Current-connection raw TCP plans for methods 1–6, 9, 10, 20–22, 47 and 54, subject to explicit variant restrictions. These use captured candidate sequence/ACK/window/timestamp state, independent serialized packet checks, scoped Linux raw sockets and actual captured TCP hashes. These adapters are **not browser/VPN verified**.
- Linux VPN proxy listener discovery uses observed process ownership and loopback listeners, without guessing HTTP versus SOCKS by port. A listener alone is never labeled verified VPN egress.
- Fixed a server request cancellation race found by the race detector.
- Fixed short-capture packet loss: capture shutdown signals dumpcap to flush and permits the Linux packet ring to drain before declaring the capture idle. Counters are still actual backend measurements.

## Evidence and tests

`evidence/browser-method37-direct.json` records the full controlled browser pipeline and links its two copied PCAPs in the same evidence directory. Its eight stages completed, original and candidate bytes were captured, and actual browser page events were observed. It establishes no VPN or middlebox claim.

`TestChromiumControlledLoopback` additionally launches real Chromium against owned HTTPS endpoints through a method proxy (method 37 fragmentation, method 38 record-version control and method 39 actual SNI splitting). `TestBrowserEightStageOwnedLocalLaboratory` exercises the existing manager, browser proxy, capture, validation, persistence and all eight stages together; it also passed under the race detector. Both are opt-in local-only suites; normal test runs explicitly skip them.

`TestRawTCPOwnedLoopbackLaboratory` exercised variant 0 for methods 1–6, 9, 10, 20–22, 47 and 54. Each has actual original/result packet evidence and independently matched candidate TCP bytes. The corresponding `raw-methodNN-variant0.json` reports and PCAPs are retained in `evidence/`. This proves those local operations, not every variant, browser compatibility, application acceptance or VPN behavior. Early runs exposed incomplete capture draining; those failed observations were not used as passing evidence.

Go unit/regression tests, frontend unit tests, TypeScript and production frontend build passed during implementation. Planner tests include stale/current TCP state, packet tampering, incomplete browser input, transcript preservation and selected record boundaries. Preflight tests cover unsupported methods, unauthorized targets, unsafe proxy addresses, protocol incompatibility and the exact 57-entry registry.

Run ordinary validation with `go test ./...`, `go vet ./...`, and `npm --prefix frontend test`, `npm --prefix frontend run build`. A suitable Go 1.26 toolchain and dependencies are required. The local browser laboratory requires an installed Chromium, a normal user account and existing capture permissions. It must never be reported passed when skipped.

## Remaining acceptance gaps

- No browser/VPN/method experiment has been validated through the user's VPN. The user requested implementation without testing the running VPN. Port 10808 was observed owned by Xray; this is connection inventory, not browser/VPN proof.
- Proxy chaining proves the selected socket path when captured. It does **not** establish the selected core's remote VPN egress. VPN path status remains `NOT_VERIFIED` until independent egress/tunnel evidence exists.
- Browser active adapters currently cover only the listed TLS variants. Every method resolves real preflight; unsupported requirements remain blocked. No universal generic packet implementation or fake success was added.
- The manual proxy supports Firefox without BiDi. The separate outer VPN adapter uses a narrowly scoped NFQUEUE rule for Method 3; a general inline TUN/UDP or server response-path engine is still unavailable.
- The dedicated TCP/TLS browser profile temporarily disables QUIC. This is disclosed in the GUI and does not alter the user's normal profile.
- Eligible subsequent browser TLS connections now receive the selected method or chain. Manual raw TCP methods remain restricted to the configured test target.
- Endpoint response headers are useful controlled server assertions; there is no independently instrumented middlebox or server packet capture. Protocol desynchronization remains `NOT_MEASURED`.
- Raw TCP adapters still need per-variant owned-namespace integration tests before promotion to `LIVE_ACTIVE_VERIFIED`. Some destructive or malformed variants may intentionally break the controlled connection; application failure is separate from operation execution.

The companion matrix is generated directly from the authoritative registry with `go run ./scripts/live-method-matrix`; it contains exactly 57 method rows and separates adapter existence from verified integration evidence.
