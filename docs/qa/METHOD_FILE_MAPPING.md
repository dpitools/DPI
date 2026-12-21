# Method file mapping

Names are copied from the actual registries, without renaming historical identities. LoadCatalogue validates the two registry layers as one logical catalogue. The AST/mapping regression test and the inventory both verify exactly 57 numbered files.

| ID | Actual registry name | File / handler | Mode |
| --- | --- | --- | --- |
| 01 | Out-of-window TCP sequence insertion | `internal/experiment/method01.go` / method01 | simulation |
| 02 | TTL-limited decoy injection | `internal/experiment/method02.go` / method02 | simulation |
| 03 | Corrupted TCP checksum insertion | `internal/experiment/method03.go` / method03 | simulation |
| 04 | Unsolicited TCP MD5 option | `internal/experiment/method04.go` / method04 | simulation |
| 05 | TCP Timestamp / PAWS rejection | `internal/experiment/method05.go` / method05 | simulation |
| 06 | In-order TCP data overlap | `internal/experiment/method06.go` / method06 | simulation |
| 07 | Tiny TLS-record boundary experiment | `internal/experiment/method07.go` / method07 | simulation |
| 08 | TCB creation with a false SYN | `internal/experiment/method08.go` / method08 | simulation |
| 09 | Resynchronization followed by desynchronization | `internal/experiment/method09.go` / method09 | simulation |
| 10 | TCB teardown with an insertion RST | `internal/experiment/method10.go` / method10 | simulation |
| 11 | TCB teardown plus TCB reversal | `internal/experiment/method11.go` / method11 | simulation |
| 12 | INTANG-style adaptive strategy selection | `internal/experiment/method12.go` / method12 | simulation |
| 13 | Simultaneous open plus injected RST | `internal/experiment/method13.go` / method13 | simulation |
| 14 | Simultaneous open with injected SYN load | `internal/experiment/method14.go` / method14 | simulation |
| 15 | Corrupted ACK in a SYN/ACK | `internal/experiment/method15.go` / method15 | simulation |
| 16 | Corrupted ACK followed by injected load | `internal/experiment/method16.go` / method16 | simulation |
| 17 | TCP window reduction by SYN/ACK editing | `internal/experiment/method17.go` / method17 | simulation |
| 18 | Triple Load | `internal/experiment/method18.go` / method18 | simulation |
| 19 | Null Flags | `internal/experiment/method19.go` / method19 | simulation |
| 20 | Innocuous Fingerprint injection | `internal/experiment/method20.go` / method20 | simulation |
| 21 | Double FIN packets | `internal/experiment/method21.go` / method21 | simulation |
| 22 | Nine ACKs | `internal/experiment/method22.go` / method22 | simulation |
| 23 | Nine induced RSTs (server-side variant) | `internal/experiment/method23.go` / method23 | simulation |
| 24 | HTTP Request Smuggling — CL/TE Parser Differential | `internal/experiment/method24.go` / method24 | offline |
| 25 | Absolute-URI / Host Header Disagreement | `internal/experiment/method25.go` / method25 | offline |
| 26 | HTTP/1.0 Downgrade with Conflicting Host Interpretation | `internal/experiment/method26.go` / method26 | offline |
| 27 | HTTP/2 Cleartext / h2c Framing | `internal/experiment/method27.go` / method27 | offline |
| 28 | HTTP Delimiter and Line-Ending Ambiguity | `internal/experiment/method28.go` / method28 | offline |
| 29 | Deep DNS Compression-Pointer Chain | `internal/experiment/method29.go` / method29 | offline |
| 30 | DNS Header Flag and Record-Count Inconsistency | `internal/experiment/method30.go` / method30 | offline |
| 31 | QUIC ACK Frame Prefixing | `internal/experiment/method31.go` / method31 | offline |
| 32 | QUIC High-Offset Decoy CRYPTO Frame | `internal/experiment/method32.go` / method32 | offline |
| 33 | Multiple QUIC ClientHello Messages | `internal/experiment/method33.go` / method33 | offline |
| 34 | QUIC SNI Punycode-Style Confusion | `internal/experiment/method34.go` / method34 | offline |
| 35 | Selective Filtering of Suspected Incoming RST/FIN Responses | `internal/experiment/method35.go` / method35 | offline |
| 36 | Triple-SYN Sequence Manipulation | `internal/experiment/method36.go` / method36 | offline |
| 37 | TLS Sub-Header Fragmentation | `internal/experiment/method37.go` / method37 | offline |
| 38 | Mixed TLS Record Versions | `internal/experiment/method38.go` / method38 | offline |
| 39 | SNI-Adaptive TLS Fragmentation | `internal/experiment/method39.go` / method39 | offline |
| 40 | ClientHello Size Inflation | `internal/experiment/method40.go` / method40 | offline |
| 41 | Protocol-Preface Priming | `internal/experiment/method41.go` / method41 | offline |
| 42 | QUICstep Connection Migration | `internal/experiment/method42.go` / method42 | local-endpoint |
| 43 | DNS Forward-Pointer and Extended-Section Name Placement | `internal/experiment/method43.go` / method43 | offline |
| 44 | DNS Multi-Question and QDCOUNT Interpretation | `internal/experiment/method44.go` / method44 | offline |
| 45 | QUIC Reserved-Bit Interpretation | `internal/experiment/method45.go` / method45 | offline |
| 46 | QUIC CRYPTO Frame Fragmentation | `internal/experiment/method46.go` / method46 | offline |
| 47 | TCP Multi-Split and Segment-Reordering Analysis | `internal/experiment/method47.go` / method47 | offline |
| 48 | IP Fragmentation and Reassembly Differential | `internal/experiment/method48.go` / method48 | offline |
| 49 | IPv6 Extension-Header Interpretation Differential | `internal/experiment/method49.go` / method49 | offline |
| 50 | UDP Length-Field and Datagram-Padding Differential | `internal/experiment/method50.go` / method50 | offline |
| 51 | TLS Record Injection | `internal/experiment/method51.go` / method51 | offline |
| 52 | TLS Record and Handshake Type/Length Manipulation | `internal/experiment/method52.go` / method52 | offline |
| 53 | SNI Byte and Extension Structure Variations | `internal/experiment/method53.go` / method53 | offline |
| 54 | HTTP Host-Header-Aware Segmentation | `internal/experiment/method54.go` / method54 | offline |
| 55 | TCP Urgent/OOB Data Interpretation Differential | `internal/experiment/method55.go` / method55 | offline |
| 56 | Client-Originated TCP SYN-Data Interpretation | `internal/experiment/method56.go` / method56 | offline |
| 57 | TCP MSS Advertisement and Peer Segmentation Analysis | `internal/experiment/method57.go` / method57 | offline |
