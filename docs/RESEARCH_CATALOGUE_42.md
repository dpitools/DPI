# Research catalogue: 42 stable entries

Catalogue definitions are data in the existing Go registry. Original names and IDs 1?23 match the DOCX. New names 24?42 match the third specification exactly. Five negative conformance claims remain separate.

Status at integration checkpoint: original fixtures/models remain available. Advanced24-41 have independent offline result/artifact/hash/storage tests. Selected disposable HTTP/TLS endpoint tests passed; the final full QA suite remains separate. No row implies a live censor result.

| ID | Exact name | Type / family | Ownership | Current evidence and capability |
|---|---|---|---|---|
| 1 | Out-of-window TCP sequence insertion | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 2 | TTL-limited decoy injection | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 3 | Corrupted TCP checksum insertion | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 4 | Unsolicited TCP MD5 option | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 5 | TCP Timestamp / PAWS rejection | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 6 | In-order TCP data overlap | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 7 | Tiny TLS-record boundary experiment | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 8 | TCB creation with a false SYN | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 9 | Resynchronization followed by desynchronization | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 10 | TCB teardown with an insertion RST | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 11 | TCB teardown plus TCB reversal | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 12 | INTANG-style adaptive strategy selection | ADAPTIVE_STRATEGY_FRAMEWORK | framework | Recent simulated-history selection; no live-path validation |
| 13 | Simultaneous open plus injected RST | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 14 | Simultaneous open with injected SYN load | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 15 | Corrupted ACK in a SYN/ACK | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 16 | Corrupted ACK followed by injected load | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 17 | TCP window reduction by SYN/ACK editing | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 18 | Triple Load | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 19 | Null Flags | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 20 | Innocuous Fingerprint injection | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 21 | Double FIN packets | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 22 | Nine ACKs | PACKET_FIXTURE_VALIDATION | client | Offline fixture/model; live response path not implemented |
| 23 | Nine induced RSTs (server-side variant) | SERVER_RESPONSE_PATH_EXPERIMENT | server | Offline fixture/model; live response path not implemented |
| 24 | HTTP Request Smuggling — CL/TE Parser Differential | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, HttpParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 25 | Absolute-URI / Host Header Disagreement | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, HttpParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 26 | HTTP/1.0 Downgrade with Conflicting Host Interpretation | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, HttpParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 27 | HTTP/2 Cleartext / h2c Framing | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, HttpParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 28 | HTTP Delimiter and Line-Ending Ambiguity | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, HttpParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 29 | Deep DNS Compression-Pointer Chain | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, DnsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 30 | DNS Header Flag and Record-Count Inconsistency | APPLICATION_PARSER_DIFFERENTIAL | OfflineAnalyzer, DnsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 31 | QUIC ACK Frame Prefixing | QUIC_EXPERIMENT | OfflineAnalyzer, QuicParser, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 32 | QUIC High-Offset Decoy CRYPTO Frame | QUIC_EXPERIMENT | OfflineAnalyzer, QuicParser, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 33 | Multiple QUIC ClientHello Messages | QUIC_EXPERIMENT | OfflineAnalyzer, QuicParser, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 34 | QUIC SNI Punycode-Style Confusion | QUIC_EXPERIMENT | OfflineAnalyzer, QuicParser, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 35 | Selective Filtering of Suspected Incoming RST/FIN Responses | OFFLINE_PACKET_ANALYSIS | OfflineAnalyzer, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 36 | Triple-SYN Sequence Manipulation | TCP_STATE_MACHINE_SIMULATION | OfflineAnalyzer, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 37 | TLS Sub-Header Fragmentation | TLS_FRAMING_EXPERIMENT | OfflineAnalyzer, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 38 | Mixed TLS Record Versions | TLS_FRAMING_EXPERIMENT | OfflineAnalyzer, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 39 | SNI-Adaptive TLS Fragmentation | TLS_FRAMING_EXPERIMENT | OfflineAnalyzer, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 40 | ClientHello Size Inflation | TLS_FRAMING_EXPERIMENT | OfflineAnalyzer, TlsParser, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 41 | Protocol-Preface Priming | PROTOCOL_RECOGNITION_EXPERIMENT | OfflineAnalyzer, DpiEmulator, ExperimentManager, MeasurementEngine | Offline protocol/analysis case tested; field result unverified |
| 42 | QUICstep Connection Migration | TRANSPORT_MIGRATION_EXPERIMENT | QuicParser, TransportAdapter, ClientAgent, ServerAgent, ExperimentManager, MeasurementEngine | Missing real migration adapter; passive observation cannot prove migration |

## Separate negative conformance tests

1. ECE/CWR special bypass claim.
2. Fake TLS Session ID claim.
3. TCP Fast Open cookie manipulation claim.
4. QUIC Initial/DCID manipulation claim.
5. Universal `0xFFFFFFFF` PAWS failure claim.

These remain unsupported bypass claims; structural and mathematical checks do not promote them to proven methods.
