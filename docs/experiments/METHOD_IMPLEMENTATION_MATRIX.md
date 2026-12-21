# Method implementation matrix

This matrix distinguishes source capability from controlled endpoint and field validation. Full final QA remains pending the main agent's final suite.

| ID | Exact method | Implemented scope | Missing / unestablished scope |
|---|---|---|---|
| 1 | Out-of-window TCP sequence insertion | Offline fixture/model plus a fixed-address Linux lab agent that observes a real handshake, sends the method-built probe, and checks exact server application bytes | Desktop live-lab runtime, independent router/server captures, and any real DPI or Direct/VPN effectiveness result |
| 2 | TTL-limited decoy injection | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 3 | Corrupted TCP checksum insertion | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 4 | Unsolicited TCP MD5 option | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 5 | TCP Timestamp / PAWS rejection | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 6 | In-order TCP data overlap | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 7 | Tiny TLS-record boundary experiment | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 8 | TCB creation with a false SYN | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 9 | Resynchronization followed by desynchronization | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 10 | TCB teardown with an insertion RST | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 11 | TCB teardown plus TCB reversal | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 12 | INTANG-style adaptive strategy selection | Recent compatible simulated-history selection | Live destination/path/protocol optimization and endpoint measurement adaptation |
| 13 | Simultaneous open plus injected RST | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 14 | Simultaneous open with injected SYN load | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 15 | Corrupted ACK in a SYN/ACK | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 16 | Corrupted ACK followed by injected load | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 17 | TCP window reduction by SYN/ACK editing | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 18 | Triple Load | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 19 | Null Flags | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 20 | Innocuous Fingerprint injection | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 21 | Double FIN packets | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 22 | Nine ACKs | Source-derived offline packet fixture and simplified model comparison | Verified live client insertion / endpoint evidence |
| 23 | Nine induced RSTs (server-side variant) | Source-derived offline packet fixture and simplified model comparison | Verified server response-path hook, actual induced client behavior and four-point captures |
| 24 | HTTP Request Smuggling — CL/TE Parser Differential | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 25 | Absolute-URI / Host Header Disagreement | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 26 | HTTP/1.0 Downgrade with Conflicting Host Interpretation | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 27 | HTTP/2 Cleartext / h2c Framing | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 28 | HTTP Delimiter and Line-Ending Ambiguity | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 29 | Deep DNS Compression-Pointer Chain | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 30 | DNS Header Flag and Record-Count Inconsistency | Shared HTTP/DNS parser profiles, exact comparisons, individual input/baseline artifacts and hashes | Current field censor result; all endpoint claims scoped to actual local adapter |
| 31 | QUIC ACK Frame Prefixing | Authenticated QUICv1 Initial/frame/CRYPTO/ClientHello offline analysis | Completed real QUIC endpoint handshake and field result |
| 32 | QUIC High-Offset Decoy CRYPTO Frame | Authenticated QUICv1 Initial/frame/CRYPTO/ClientHello offline analysis | Completed real QUIC endpoint handshake and field result |
| 33 | Multiple QUIC ClientHello Messages | Authenticated QUICv1 Initial/frame/CRYPTO/ClientHello offline analysis | Completed real QUIC endpoint handshake and field result |
| 34 | QUIC SNI Punycode-Style Confusion | Authenticated QUICv1 Initial/frame/CRYPTO/ClientHello offline analysis | Completed real QUIC endpoint handshake and field result |
| 35 | Selective Filtering of Suspected Incoming RST/FIN Responses | Passive RST/FIN context through shared TCP analysis | Sender authenticity / active response filtering / field outcome |
| 36 | Triple-SYN Sequence Manipulation | Independent triple-SYN fixture and shared TCP state observations | Real endpoint triple-SYN acceptance and distinct actual DPI state |
| 37 | TLS Sub-Header Fragmentation | Shared TLS framing/handshake/SNI/padding analysis plus actual disposable Go TLS baseline/candidate checks | Other TLS endpoint compatibility / current field effectiveness |
| 38 | Mixed TLS Record Versions | Shared TLS framing/handshake/SNI/padding analysis plus actual disposable Go TLS baseline/candidate checks | Other TLS endpoint compatibility / current field effectiveness |
| 39 | SNI-Adaptive TLS Fragmentation | Shared TLS framing/handshake/SNI/padding analysis plus actual disposable Go TLS baseline/candidate checks | Other TLS endpoint compatibility / current field effectiveness |
| 40 | ClientHello Size Inflation | Shared TLS framing/handshake/SNI/padding analysis plus actual disposable Go TLS baseline/candidate checks | Other TLS endpoint compatibility / current field effectiveness |
| 41 | Protocol-Preface Priming | Distinct prefix and staged recognition models | Cooperating live protocol-adaptation transport, endpoint transition and field outcome |
| 42 | QUICstep Connection Migration | Passive CID/path-change observation and real-adapter interface | Implemented migration-capable transport, cooperating peer, authenticated validated path and application continuity |
