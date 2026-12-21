# Exact feature status

This is a tested browser analyzer, offline model workbench and selected Linux browser experiment adapters. It does **not** yet fulfill the complete master specification. The [December 12, 2026 browser verification report](qa/BROWSER_ADAPTER_VERIFICATION_2026-12-12.md) records current method/variant limits, local endpoint evidence and rebuilt artifacts.

| Area | Current state |
|---|---|
| Browser UI, embedded assets, REST/SSE, authentication, SQLite | Implemented and exercised |
| Windows passive loopback capture, BPF, save/reopen | Exercised with actual Npcap packets |
| PCAP/PCAPNG parsing and retained-packet export | Unit/integration tested |
| Native shared packet decoder and TCP analysis | Tested; observations/inferences labeled |
| TCP first/last-arrival reconstruction, wrap/overlap/gaps | Tested bounded reconstruction |
| Full RFC 9293 closing-state fidelity and accepted endpoint state | Incomplete; passive trace cannot directly reveal internal endpoint state |
| Packet protocol details and byte highlighting | Exercised in Chrome |
| DNS/TLS/QUIC views | Native supported fields + optional TShark; not complete native Wireshark protocol parity |
| Cross-record TLS ClientHello metadata | Native Go tested |
| TLS key-log import | Implemented protected storage; arbitrary encrypted sessions are not decryptable |
| Optional TShark filtering and dissection | Exercised against the installed TShark |
| 57 method descriptors and 22 original independent packet builders | Present, source-derived and tested; protocol-specific methods use their own engines |
| Method 12 | Matching recent simulated-measurement selection, separate from packet generators |
| Method fixtures and 20-repeat model trials | Working offline, explicitly simulated; repetition is deterministic, not a live success rate |
| Five negative protocol-conformance modules | Offline structural/mathematical checks; unsupported bypass claims remain unsupported |
| Live client-side insertion methods | Selected Linux TCP, TLS, HTTP and QUIC browser variants are connected and locally tested; see the verification report. Method 1 also retains its separate client workspace. Remote DPI effectiveness is unmeasured. |
| Live server SYN/ACK NFQUEUE transformation methods | NOT IMPLEMENTED |
| Linux namespace setup/verification/cleanup and baseline agents | Separate lab scripts and rebuilt Linux/Windows agents are available; current browser verification uses owned loopback endpoints |
| Linux interception integrated with browser | Owned-socket nftables/NFQUEUE interception runs inside the application with CAP_NET_ADMIN and CAP_NET_RAW; a separate privileged helper service remains unimplemented |
| Actual four-point live experiment orchestration | NOT IMPLEMENTED |
| VPN provider/process/interface/route inventory | Implemented observations; actual connectivity can remain unknown |
| Linux destination-specific route lookup | Implemented in VPN Manager; reports kernel-selected interface/source/gateway for a literal IP without sending traffic or changing routes; runtime lookup still needs desktop verification |
| Protected VPN configuration import | Tested; scripts/hooks and public proxy inbounds rejected |
| Native provider connect/disconnect code | Explicit confirmation, only managed sessions; real provider lifecycle not exercised |
| v2rayN external lifecycle controls | Unsupported without a documented usable controller; process observation only |
| Automatic VPN reconnect and route-recovery validation | NOT IMPLEMENTED; endpoint returns explicit 501 |
| Independent inner/outer capture pipelines and correlation IDs | Implemented; simultaneous two-adapter runtime validation still pending |
| Complete VPN packet-by-packet correlation / split-tunnel / proxy route proof | Partial and conservative; unresolved paths remain UNKNOWN |
| Direct-vs-provider automated live comparison measurements | NOT IMPLEMENTED |
| Android v2rayNG companion | Future protocol design only; no Android control claimed |
| Capture rotation, full-disk packet index, arbitrary historical packet access | NOT IMPLEMENTED; native queries are limited to the retained window |
| Per-process attribution, full RTT/DNS timing analytics | Not complete |
| Chrome browser integration | Exercised |
| Linux Chromium/Snap and Firefox/Edge | Linux Chromium and installed Snap exercised, including released-binary browser/capture runs. Firefox manual-proxy backend tested; actual Firefox and Edge automation remain unverified. |
| Current Iranian/Chinese ISP evasion | Not measured, not claimed |

## What must happen before calling the full product finished

1. Extend the owned-socket Linux interception into a separate privileged service and add full topology verification.
2. Implement and individually exercise client/server hooks for the numbered methods, including real endpoint application-byte verification and independent client/router-ingress/router-egress/server captures.
3. Keep unverified historical hypotheses as configurable models; do not infer real DPI behavior from a toy emulator.
4. Add durable packet indexing, capture rotation, broader statistics and the remaining Wireshark workflow details.
5. Validate each installed VPN provider on Windows and Ubuntu, including permission denial, process exit, route restoration and reconnection. Add real comparison trials and evidence-based path correlation.
6. Run the complete cross-platform integration suite and publish measured limits.
