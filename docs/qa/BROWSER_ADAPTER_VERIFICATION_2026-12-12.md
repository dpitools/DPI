# Browser adapter verification — December 12, 2026

Update December 13: receiver-side browser adapters for 14–19 and 23 were added
and the binaries rebuilt. The current total is 49 methods with browser adapters.
See [receiver operations, new verification and artifact manifest](BROWSER_RECEIVER_ADAPTERS_2026-12-13.md).
The results below describe the December 12 build.

The requested adapters operate on actual browser connections, requests, or QUIC
Initial datagrams. Availability below means the selected operation can execute;
it does not imply that every variant loads a page or bypasses a particular DPI.
Variant numbers are the zero-based IDs used by the API and catalogue.

Live browser execution currently requires Linux. The Windows executables retain
offline analysis, fixture/import workflows and supported local endpoint features;
they do not provide the Linux browser interception path. Linux TCP interception
requires CAP_NET_ADMIN, CAP_NET_RAW, nftables/NFQUEUE and capture permissions.
Automatic Chromium must run from the desktop account; manual Firefox uses the
owned local HTTP proxy for TCP/TLS/cleartext HTTP.

## Requested TCP adapters

These methods apply to proxy-owned browser sockets on DIRECT or a selected,
routed VPN_TUN interface. HTTP/SOCKS upstream proxies cannot carry forged TCP
packets. Unrelated, unmarked application sockets bypass the interceptor.

| Method | Browser variants | Limits |
| --- | --- | --- |
| 6 | 0–5 | Overlap, conflicting bytes and gap controls can disrupt TLS. |
| 8 | 0 | False SYN insertion is an experiment, not a browsing guarantee. |
| 9 | 0 | Uses observed peer handshake/window for out-of-window insertion. |
| 10 | 0 | Invalid-checksum reset insertion. |
| 11 | 0 | False handshake/reset sequence can disrupt connections. |
| 20 | 0 | Invalid-checksum fingerprint insertion. |
| 21 | 0–3 | FIN insertion before the genuine SYN. |
| 22 | 0–10 | Handshake ACK copies, with complete wire checksums. |
| 35 | 0–2 | Suppresses selected stale closures only with observed sequence evidence. |
| 36 | 0–3 | Triple-SYN sequence/control operations. |
| 47 | 0–7 | Variant 8 needs coordinated simultaneous connections. |
| 48 | 0–4, 6–7 | IPv4 fragmentation; 5 is capture truncation, 8 needs a scheduler, 9 would change IP family. |
| 49 | 0–8, 10 | Requires IPv6; variant 9 is capture truncation. |
| 55 | 0–11, 13 | Urgent/OOB packet controls; 12 is capture truncation, 14–15 require control of peer application delivery. |
| 56 | 0, 2 | Ordinary no-SYN-payload controls only. SYN data/TFO variants need a socket that owns payload and kernel sequence state. |
| 57 | 0–2, 4, 14–15 | Client MSS advertisements, including diagnostic invalid/zero values. Other variants require peer, MTU or capture controls. Variant 1 requires IPv6. |

TCP tests delivered original application bytes in 18 real NFQUEUE loopback
cases: 6/1, 9/0, 10/0, 20/0, 21/0, 22/0, 35/0, 36/1, 47/2, 48/1,
48/2, 49/1, 49/2, 49/3, 49/5, 55/1, 56/0 and 57/4. Kernel TCP
retransmissions were zero in those observed runs. Socket isolation and temporary
rule cleanup are checked separately. Unlisted diagnostic variants are not
promoted to successful browsing by these representative endpoint tests.

## Requested TLS adapters

These run on actual ClientHello input over DIRECT, VPN_TUN, or an explicitly
configured HTTP/SOCKS VPN_PROXY upstream. The adapter requires one complete
ClientHello record with valid structure and at most 16 KiB of plaintext; record
fragmentation in its output preserves browser handshake bytes where stated.

| Method | Browser variants | Authentication boundary |
| --- | --- | --- |
| 40 | 0–10 | Padding rewrites change the authenticated transcript; all variants are diagnostic. Browser TLS cooperation is required for authenticated padding changes. |
| 51 | 0–7 | Variant 0 is unchanged control; 1–7 inject or damage records and are diagnostic. |
| 52 | 0–10 | Variant 0 is control and 7 fragments records without changing handshake bytes. Other variants are diagnostic framing/handshake mutations. |
| 53 | 0–13 | Variant 0 preserves input; 1–13 change SNI/extension structure and are diagnostic. SNI ordering preserves the final pre_shared_key extension. |

All 44 TLS variant plans passed actual tls.Client input and tamper-rejection
checks. TLS 1.2 and TLS 1.3 authenticated handshakes and application round trips
passed for method 39/0, 51/0, 52/0, 52/7 and 53/0. Padding 40/0 and SNI
53/6 rewrites failed authentication as expected. Targeted TLS/chain tests passed
with the Go race detector. Ordered chain composition remains limited to methods
7, 37, 38 and 39 with their compatible variants.

## Requested cleartext HTTP adapters

These support bodyless GET/HEAD requests to the selected HTTP destination over
DIRECT or VPN_TUN. They cannot rewrite HTTP headers inside encrypted HTTPS.

| Method | Browser variants |
| --- | --- |
| 24 | 1, 3–5 |
| 25 | 1 |
| 26 | 1–2, 4 |
| 27 | 0: HTTP/2 prior knowledge with response translation |
| 28 | 0–3, 8 |
| 54 | 0–1, 8, 10–16, 18–19 |

All 25 available HTTP/1 variant operations were tested against a real local
endpoint. The leading-CRLF diagnostic (28/2) correctly produced a measured 400
rejection before the application handler; the other tested requests reached the
handler with the expected method, authority and header changes. Method 27
completed real HTTP/2 GET and HEAD requests with translated responses. Tests
also cover fragmented response frames, malformed responses, header continuation
and cancellation. Unsupported ambiguous-authority, incomplete framing and packet
interception variants remain unavailable in this request adapter.

## Requested QUIC/UDP adapters

A dedicated Chromium instance maps the selected destination to an owned UDP
relay. Supported paths are DIRECT and VPN_TUN; an HTTP CONNECT proxy or manual
Firefox HTTP proxy does not carry QUIC. The adapter authenticates the actual
QUICv1 Initial and preserves opaque coalesced packet suffixes. Browser packet
number ownership, connection IDs, ACK ranges and datagram size must be preserved
by fragmentation variants.

| Method | Browser variants | Limits |
| --- | --- | --- |
| 31 | 0–2 | ACK-prefix diagnostics. |
| 32 | 0–2 | High-offset CRYPTO diagnostics. |
| 33 | 0–2 | Multiple-ClientHello diagnostics. |
| 34 | 0–2 | SNI transcript diagnostics. |
| 42 | None | Requires authenticated browser/peer migration and path-validation cooperation. Local migration endpoint mode remains separate. |
| 45 | 0–7 | Reserved-bit diagnostics; variant 1 is control. |
| 46 | 0–1, 3–8, 10 | Variants 2 and 9 need additional browser-owned packet numbers and remain unavailable. |
| 50 | 0–1 | IPv4/IPv6 datagram controls. Variants 2–10 require raw UDP header interception. |

Seven real quic-go relay handshake/application tests passed: 50/0, 45/1,
46/1, 46/0, 46/3, 46/5 and 46/10. This includes the fragmentation
handshakes that failed in the previous session. Diagnostics can intentionally
prevent a successful page load; relay execution and endpoint acceptance remain
separate evidence.

Eight actual Chromium HTTP/3 runs also passed through the owned relay, with
dumpcap evidence and all eight pipeline stages completed: 50/0 (IPv4), 50/1
(IPv6), 45/1, 46/0, 46/1, 46/3, 46/5 and 46/10. Each run checked the
exact outbound socket tuple, captured candidate bytes and HTTP/3 telemetry.

## Browser and released binary verification

Twenty actual Chromium TCP/TLS pipeline cases passed, including method 39,
TCP methods 6, 9, 10, 20, 47, 48, 55, 56 and 57, TLS controls 51 and 53,
record fragmentation 52/7, local HTTP/SOCKS upstreams, an HTTP error response
and cancellation. The error and STOP cases verify accurate failure reporting
and cleanup. An owned local proxy does not prove a remote VPN path.

The installed Snap Chromium launcher passed methods 7, 37, 38 and 39 on a
bounded repeat. An initial cold method 7 launch timed out once at 20 seconds;
the repeat completed all four in 1.57 seconds. Discovery preserves the Snap
wrapper, and disposable profiles share Snap's common directory so CDP can be
read. The browser sandbox and host security policy were preserved.

The final compiled `bin/medodpi` was then started as desktop UID 1000,
with disposable application data. Its health endpoint, session authentication,
57 capability entries, embedded HTML/JavaScript/CSS and browser workspace
passed checks. Methods 39/0 and 6/1 each loaded the local HTTPS page through
the installed Snap Chromium, completed all eight stages and matched captured
method bytes. Capture stopped afterward and the owned backend exited cleanly.

## Final verification status

| Check | Result |
| --- | --- |
| TCP real loopback cases | PASS: 18 cases; zero observed kernel retransmissions. |
| TLS variant and authenticated endpoint checks | PASS: 44 variant plans; TLS 1.2/1.3 and race tests above. |
| HTTP endpoint checks | PASS: 25 HTTP/1 operations, HTTP/2 GET/HEAD and error/cancellation cases. |
| QUIC real quic-go relay checks | PASS: seven handshake/application cases above. |
| Frontend unit tests | PASS: 16 tests. |
| Playwright browser integration | PASS: 17 tests. |
| Actual Chromium and packet capture laboratory | PASS: 20 TCP/TLS cases and eight HTTP/3 cases; installed Snap 7/37/38/39 repeat passed. |
| Final full Go tests and vet | PASS: `go test ./...` and `go vet ./...` in the final build. |
| Final Go race checks | PASS: browser, experiment, QUIC engine and server packages. |
| Final frontend production build | PASS: clean `npm ci`, TypeScript checks, 16 unit tests and production bundle. |
| Final Playwright browser integration | PASS: 17 tests against a freshly compiled backend (26.4 seconds). |
| Released Linux binary | PASS: non-root startup, embedded UI, authenticated capabilities and actual 39/0 + 6/1 browser/capture runs. |
| Linux binaries and Windows executables | PASS: all three Linux amd64 and all three Windows amd64 artifacts rebuilt; ELF/PE and Go build metadata verified. Windows runtime untested. |

Final commands:

```bash
bash scripts/build.sh
go test -race ./internal/browser ./internal/experiment ./internal/protocol/quicengine ./internal/server
node scripts/test-browser.mjs
```

Go commands used project-local GOPATH, GOMODCACHE and GOCACHE. The build script
performs frontend installation/checks/build, all Go tests and vet, then builds
the three native binaries and cross-compiles the Windows executables.

Artifacts are `bin/medodpi`, `bin/client-agent`,
`bin/server-agent` and their `.exe` counterparts. Matching Linux copies
are in `bin/linux-amd64/`. Artifact sizes, platforms and SHA256 digests
are recorded in [the build manifest](BROWSER_ADAPTER_BUILD_2026-12-12.json)
and [bin/SHA256SUMS](../../bin/SHA256SUMS). Windows executables were verified
as PE32+ amd64 builds; no Windows runtime or Wine was available.

Both Linux MedoDPI binaries have `cap_net_admin,cap_net_raw=ep` and are
owned by the desktop account, so the tested browser workflow runs without sudo.
Capture uses the host's installed dumpcap permissions. Rebuilding or copying a
binary can remove file capabilities; restore them for the copy being used:

```bash
sudo setcap cap_net_admin,cap_net_raw+ep ./bin/medodpi
./bin/medodpi --open=false --data=./data
```

Test evidence is retained in
[browser-adapter-evidence-2026-12-12.tar.gz](browser-adapter-evidence-2026-12-12.tar.gz),
containing loopback reports, captures and laboratory logs. Final build, race,
Playwright and released-binary logs are in `browser-adapter-2026-12-12-logs/`.
Existing user VPN configuration and routes were preserved. The VPN_TUN routing
and binding paths are implemented and checked by tests, but no external VPN
provider lifecycle or remote tunnel effectiveness was exercised in this work.

DNS methods 29, 30, 43 and 44 were deliberately left untouched. The user
previously reported that method 39 opened filtered sites on their Iran path.
These local tests validate construction, integration and endpoint behavior; no
new Iran/ISP effectiveness result is inferred from them.

Source of availability: `internal/experiment/browser_tcp.go`,
`browser_tls_extended.go`, `browser_http.go`, `browser_quic.go`, and
`internal/server/browser_live.go`. Runtime capability responses are authoritative
for the executing platform and selected path.
