# Original method reconciliation

Audit date: 2026-12-04. Authority: `../packet_level_dpi_step_by_step_go_workbook.docx`; the file was read as DOCX XML, including paragraphs, table text, code examples and references. A text extraction is retained at `research/workbook-extracted.txt`. This is a source reconciliation, not a new field measurement.

| ID | Exact workbook heading | Existing registry heading | Reconciliation |
|---|---|---|---|
| 1 | Out-of-window TCP sequence insertion | Out-of-window TCP sequence insertion | Exact match |
| 2 | TTL-limited decoy injection | TTL-limited decoy injection | Exact match |
| 3 | Corrupted TCP checksum insertion | Corrupted TCP checksum insertion | Exact match |
| 4 | Unsolicited TCP MD5 option | Unsolicited TCP MD5 option | Exact match |
| 5 | TCP Timestamp / PAWS rejection | TCP Timestamp / PAWS rejection | Exact match |
| 6 | In-order TCP data overlap | In-order TCP data overlap | Exact match |
| 7 | Tiny TLS-record boundary experiment | Tiny TLS-record boundary experiment | Exact match |
| 8 | TCB creation with a false SYN | TCB creation with a false SYN | Exact match |
| 9 | Resynchronization followed by desynchronization | Resynchronization followed by desynchronization | Exact match |
| 10 | TCB teardown with an insertion RST | TCB teardown with an insertion RST | Exact match |
| 11 | TCB teardown plus TCB reversal | TCB teardown plus TCB reversal | Exact match |
| 12 | INTANG-style adaptive strategy selection | INTANG-style adaptive strategy selection | Exact match |
| 13 | Simultaneous open plus injected RST | Simultaneous open plus injected RST | Exact match |
| 14 | Simultaneous open with injected SYN load | Simultaneous open with injected SYN load | Exact match |
| 15 | Corrupted ACK in a SYN/ACK | Corrupted ACK in a SYN/ACK | Exact match |
| 16 | Corrupted ACK followed by injected load | Corrupted ACK followed by injected load | Exact match |
| 17 | TCP window reduction by SYN/ACK editing | TCP window reduction by SYN/ACK editing | Exact match |
| 18 | Triple Load | Triple Load | Exact match |
| 19 | Null Flags | Null Flags | Exact match |
| 20 | Innocuous Fingerprint injection | Innocuous Fingerprint injection | Exact match |
| 21 | Double FIN packets | Double FIN packets | Exact match |
| 22 | Nine ACKs | Nine ACKs | Exact match |
| 23 | Nine induced RSTs (server-side variant) | Nine induced RSTs (server-side variant) | Exact match |

All 23 IDs and exact headings match the current Go registry and the original master specification. No method is removed, merged or renumbered. Method 12 remains an adaptive framework, not a packet constructor. Methods 13?19 and 23 retain server-response-path ownership. Methods 20?23 target the distinct 2020 Iranian protocol whitelister, not universal DPI behavior.

The workbook's Method 1 laboratory recipe uses `RCV.NXT + EffectiveWindow + 1`; the TCP right boundary itself is exclusive at `RCV.NXT + EffectiveWindow`. The existing implementation exposes the exclusive boundary and a separate historical `+1` variant. Window scaling needs an observed negotiated handshake and must not scale SYN windows.

Method 4's placeholder MD5 digest tests structure and unsolicited-option behavior; it is not valid TCP-MD5 authentication. Method 5 requires negotiated directional timestamps and wrap-aware PAWS arithmetic. Method 7's tiny TLS records are separate from TCP segmentation and do not establish current Iranian effectiveness. Method 18's historical Kazakhstan HTTP result is not an Iranian result. Method 23 must observe actual client-induced RSTs rather than count generated SYNACK stimuli as responses.

Five negative claims (ECE/CWR, fake Session ID, TFO cookie, QUIC Initial/DCID, universal 0xFFFFFFFF PAWS failure) remain outside IDs 1?42.

At expansion baseline, the original 22 builders and simplified model comparisons are present; none of the 23 has an implemented and validated live client/server interception harness. Existing tests prove only the behaviors named by the tests. See `feature-status.md` for those pre-existing gaps.

Source SHA-256: `3fa2a265f581392020bd8cb71324abfc0199b5d37b6ba4f77f31959e642cf1a7`.

The official2020 USENIX presentation title says "Protocol Whitelister" while the downloadable PDF heading says "Protocol Filter". Both refer to the same source; this title variant does not change original20-23 identity. The workbook describes unprefixed namespaces and private default routes; the actual app uses `mdpi-` ownership names and explicit private-subnet routes without a host/public default path. This is a documented isolation improvement, not a method renumbering. The DOCX contains no embedded media; its diagrams are text/tables and were included in the XML extraction.
