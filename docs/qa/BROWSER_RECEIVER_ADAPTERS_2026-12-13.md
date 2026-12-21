# Receiver browser adapters — December 13, 2026

Methods **14, 15, 16, 17, 18, 19 and 23** now have Linux receiver-side
browser adapters. There are **49 methods with browser adapters** in this build.
Availability remains specific to a method, variant, platform and outbound path.

The adapters process a genuine SYN/ACK for an application-owned upstream TCP
socket after it arrives at this host. They support **DIRECT** and an existing
destination-routed **VPN_TUN**. With a tunnel, processing occurs after tunnel
decryption. Automatic Chromium and the manual Firefox HTTP proxy use the same
adapter; receiver methods require an exact authorized HTTPS target. Other
CONNECT authorities are rejected. HTTP/SOCKS upstream VPN proxies are excluded.

| Method | Zero-based browser variants | Receiver operation |
| --- | --- | --- |
| 14 | 0 | Deliver a SYN followed by a SYN carrying a small payload. |
| 15 | 0–5 | Corrupt the SYN/ACK acknowledgement; variant 1 preserves it. Variants 2–5 preserve actual timestamp/MSS values while changing option layout; the genuine reply must contain those options. |
| 16 | 0–1 | Deliver a bad-acknowledgement reply and a payload-bearing SYN/ACK in the selected order. |
| 17 | 0 | Advertise a receive window of 10 locally and remove Window Scale while preserving MSS, timestamps and unrelated options. |
| 18 | 0–3 | Deliver payload-bearing SYN/ACK copies; default 0 and variant 3 use three copies. |
| 19 | 0 | Deliver a copy with all TCP flags cleared followed by the genuine SYN/ACK. |
| 23 | 0 | Deliver nine bad-acknowledgement SYN/ACK copies followed by the genuine SYN/ACK; count the receiver's actual outbound resets. |

The first matching SYN/ACK is transformed once per socket. Later genuine
retransmissions pass unchanged. Unmarked application sockets bypass the queue.
Local injections use a separate mark to avoid recursive processing; temporary
rules are removed at STOP or completion. These adapters need Linux
CAP_NET_ADMIN, CAP_NET_RAW, nftables/NFQUEUE and capture permissions.

Local reply editing does not place the changed server packet on the remote
server-to-client path before the ISP's DPI. Receiver-generated resets can leave
the host; only observed resets are counted. These adapters are receiver-side
versions of the registered server-response experiments, and do not reproduce
every property of a server-side deployment. Page loading, local verdicts and
remote DPI effectiveness remain separate results.

Reports record the genuine incoming packet hash, candidate hashes, successful
local injection/replacement counts and observed outbound resets. LOCAL_IN can
see a completed TCP checksum where AF_PACKET capture retained an offload seed;
verification normalizes only that checksum field. Tuple, sequence numbers,
flags, options, payload and IP bytes still need to match. A successful local
queue verdict is reported as local submission, rather than a captured remote
transmission. Connection failure retains any completed receiver operation.

| Verification | Result |
| --- | --- |
| Variant construction | PASS: all 16 variants for IPv4 and IPv6, complete checksums, option preservation, one-shot behavior and input/tampering checks. |
| Real kernel TCP sockets | PASS: 32 IPv4/IPv6 cases; exact application exchanges succeeded on this Linux kernel. Method 23 observed nine outbound resets per connection. |
| Isolated routed peer | PASS: seven methods against an echo server across a veth link in separate network namespaces. All application exchanges succeeded; method 23 observed nine resets. Host VPN/routes were preserved. |
| Installed Snap Chromium and dumpcap | PASS: eight pipeline cases across the seven methods plus method 15's unchanged control. Local pages loaded; all eight stages, reply captures and local verdicts verified. |
| Final released Linux binary | PASS: nine actual browser/capture runs: 14, 15, 16, 17, 18, 19, 23, plus existing methods 39 and 6. UID 1000, sandbox enabled, disposable data/profiles and clean shutdown. |
| Go tests and vet | PASS: full suite and vet through the final build script. |
| Race detector | PASS: full experiment/server packages; final browser/receiver server checks also passed after report-label refinements. |
| Frontend | PASS: TypeScript, 16 unit tests and production bundle; all 18 Playwright tests passed, including receiver target/variant/path controls. |
| Artifacts | PASS: Linux amd64 and Windows amd64 application/client-agent/server-agent rebuilt; ELF/PE and Go metadata checked. Windows runtime untested. |

The new browser/capture cases used the installed Snap Chromium as desktop UID
1000. Local laboratory success does not guarantee that another OS/kernel,
remote endpoint or ISP accepts these diagnostics. External VPN provider
lifecycle and Iran effectiveness were not tested.

The rebuilt binaries are in `bin/`, with matching native copies in
`bin/linux-amd64/`. Both Linux MedoDPI copies have
`cap_net_admin,cap_net_raw=ep`. Run the application as your normal account:

```bash
./bin/medodpi --open=false --data=./data
```

Artifact sizes and checksums are in
[BROWSER_ADAPTER_BUILD_2026-12-13.json](BROWSER_ADAPTER_BUILD_2026-12-13.json)
and [bin/SHA256SUMS](../../bin/SHA256SUMS). New test logs are retained in
`browser-receiver-2026-12-13-logs/`; loopback reports and captures are in
[browser-receiver-evidence-2026-12-13.tar.gz](browser-receiver-evidence-2026-12-13.tar.gz).

DNS methods 29, 30, 43 and 44 remain unchanged. Method 13 remains unavailable
as a browser adapter, along with 12, 41 and 42. Existing variant limits for
the other families are in the
[December 12 verification](BROWSER_ADAPTER_VERIFICATION_2026-12-12.md).
