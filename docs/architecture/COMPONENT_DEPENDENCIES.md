# Shared component dependencies

| Owner | Actual source | Consumers |
|---|---|---|
| Passive capture / PCAP read-write | `internal/capture` | Packet analyzer, archive import/export, primary/inner/outer observations. |
| Packet decode / TLS semantics | `internal/packet` | Capture pipeline, original fixtures, shared TCP analysis, advanced TLS and QUIC ClientHello analysis. |
| TCP arithmetic / state / stream | `internal/tcp`, `internal/flow` | Live/import analysis and original/TCP research; no per-method tracker copies. |
| HTTP engine | `internal/protocol/httpengine` | Methods24-28, parser API, controlled HTTP/h2c endpoint comparisons. |
| DNS engine | `internal/protocol/dnsengine` | Methods29-30, UDP/TCP parsing, bounded name pointers and resolver adapter. |
| QUIC engine | `internal/protocol/quicengine` | Methods31-34, shared TLS ClientHello interpretation, passive CID/path observation for42. |
| Parser result/comparison | `internal/protocol/differential` | HTTP/DNS/TLS/QUIC/recognition interpretations and exact field-path differences. |
| TCP response analysis | `internal/protocol/tcpanalysis` | Method35 passive RST/FIN context and36 triple-SYN evidence through shared TCP tracker. |
| Protocol recognition | `internal/protocol/recognizer` | Method41 prefix and staged recognition models. |
| Registry and lifecycle | `internal/experiment` | Original and advanced entries, compatibility, baseline/candidate/trial/artifact results. |
| Persistence | `internal/storage` | Existing records/settings, transaction-safe batches, compatible research views. |
| VPN observation/control | `internal/vpn` | Provider discovery, protected profile operations and route/capture context. |

See the42 individual rows in `../METHOD_DEPENDENCY_MATRIX.md`. A parser dependency can be available offline while an agent/transport dependency for a live test remains unavailable. Unknown dependencies must not silently permit live execution.
