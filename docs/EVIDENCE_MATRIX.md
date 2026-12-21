# Evidence matrix

Verified against primary sources retrieved on2026-12-04. Source publication, historical experiment date and our retrieval date are distinct. No field trials were performed by MedoDPI. Null trial counts mean unavailable, not zero.

| ID | Exact catalogue name | Primary support / related context | Reported environment | Current effectiveness status |
|---|---|---|---|---|
| 1 | Out-of-window TCP sequence insertion | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 2 | TTL-limited decoy injection | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 3 | Corrupted TCP checksum insertion | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 4 | Unsolicited TCP MD5 option | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 5 | TCP Timestamp / PAWS rejection | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 6 | In-order TCP data overlap | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 7 | Tiny TLS-record boundary experiment | RFC8446; workbook explicitly marks tiny-boundary claim unverified | Framing hypothesis; no verified Iran2026 result | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 8 | TCB creation with a false SYN | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 9 | Resynchronization followed by desynchronization | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 10 | TCB teardown with an insertion RST | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 11 | TCB teardown plus TCB reversal | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 12 | INTANG-style adaptive strategy selection | IMC2017 | Historical China stateful censorship; strategy/path dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 13 | Simultaneous open plus injected RST | SIGCOMM2020 Table2 | Historical China; protocol dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 14 | Simultaneous open with injected SYN load | SIGCOMM2020 Table2 | Historical China; protocol dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 15 | Corrupted ACK in a SYN/ACK | SIGCOMM2020 Table2 | Historical China; protocol dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 16 | Corrupted ACK followed by injected load | SIGCOMM2020 Table2 | Historical China; protocol dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 17 | TCP window reduction by SYN/ACK editing | SIGCOMM2020 Table2 | Historical Iran HTTP/HTTPS; India/Kazakhstan HTTP; China protocol dependent | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 18 | Triple Load | SIGCOMM2020 Table2 | Historical Kazakhstan HTTP | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 19 | Null Flags | SIGCOMM2020 Table2 | Historical Kazakhstan HTTP | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 20 | Innocuous Fingerprint injection | FOCI2020-IRAN ?5.3 | Historical Iranian protocol filter, separate from ordinary DPI | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 21 | Double FIN packets | FOCI2020-IRAN ?5.3 | Historical Iranian protocol filter, separate from ordinary DPI | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 22 | Nine ACKs | FOCI2020-IRAN ?5.3 | Historical Iranian protocol filter, separate from ordinary DPI | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 23 | Nine induced RSTs (server-side variant) | FOCI2020-IRAN ?5.3 | Historical Iranian protocol filter, separate from ordinary DPI | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 24 | HTTP Request Smuggling — CL/TE Parser Differential | RFC9112/9113; DMAP2025 is parser-fingerprinting context | No exact Iranian tactic success verified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 25 | Absolute-URI / Host Header Disagreement | RFCs; FOCI2025-IRAN is related context only | Related Iran DNS Apr2024 / HTTP Aug2024 observations; exact catalogue tactic unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 26 | HTTP/1.0 Downgrade with Conflicting Host Interpretation | RFCs; FOCI2025-IRAN is related context only | Related Iran DNS Apr2024 / HTTP Aug2024 observations; exact catalogue tactic unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 27 | HTTP/2 Cleartext / h2c Framing | RFC9112/9113; DMAP2025 is parser-fingerprinting context | No exact Iranian tactic success verified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 28 | HTTP Delimiter and Line-Ending Ambiguity | RFCs; FOCI2025-IRAN is related context only | Related Iran DNS Apr2024 / HTTP Aug2024 observations; exact catalogue tactic unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 29 | Deep DNS Compression-Pointer Chain | Protocol standards / third-spec research requirement | No exact empirical technique result verified in this audit | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 30 | DNS Header Flag and Record-Count Inconsistency | RFCs; FOCI2025-IRAN is related context only | Related Iran DNS Apr2024 / HTTP Aug2024 observations; exact catalogue tactic unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 31 | QUIC ACK Frame Prefixing | RFC9000/9001/8446; proper IDNA for34 | QUIC frame/hostname hypothesis; Iran-specific success unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 32 | QUIC High-Offset Decoy CRYPTO Frame | RFC9000/9001/8446; proper IDNA for34 | QUIC frame/hostname hypothesis; Iran-specific success unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 33 | Multiple QUIC ClientHello Messages | RFC9000/9001/8446; proper IDNA for34 | QUIC frame/hostname hypothesis; Iran-specific success unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 34 | QUIC SNI Punycode-Style Confusion | RFC9000/9001/8446; proper IDNA for34 | QUIC frame/hostname hypothesis; Iran-specific success unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 35 | Selective Filtering of Suspected Incoming RST/FIN Responses | RFCs; FOCI2025-IRAN is related context only | Related Iran DNS Apr2024 / HTTP Aug2024 observations; exact catalogue tactic unverified | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 36 | Triple-SYN Sequence Manipulation | Protocol standards / third-spec research requirement | No exact empirical technique result verified in this audit | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 37 | TLS Sub-Header Fragmentation | RFC8446; DMAP2025 parser ambiguity context | TLS framing hypothesis; no current Iran-specific validation | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 38 | Mixed TLS Record Versions | RFC8446; DMAP2025 parser ambiguity context | TLS framing hypothesis; no current Iran-specific validation | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 39 | SNI-Adaptive TLS Fragmentation | RFC8446; DMAP2025 parser ambiguity context | TLS framing hypothesis; no current Iran-specific validation | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 40 | ClientHello Size Inflation | RFC8446; DMAP2025 parser ambiguity context | TLS framing hypothesis; no current Iran-specific validation | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 41 | Protocol-Preface Priming | FOCI2020-IRAN protocol-recognition context | Historical Iran whitelister context; new transport adaptation not reproduced | FIELD_RESULT_UNVERIFIED in MedoDPI |
| 42 | QUICstep Connection Migration | QUICSTEP2026 ?4.3; RFC9000 | China (Alibaba VM / owned AWS server); compatibility scans2024; publication2026 | FIELD_RESULT_UNVERIFIED in MedoDPI |

## Evidence does not transfer between entries

- A multi-country paper is not evidence that every tactic worked in every country. SIGCOMM2020 Table2 explicitly separates protocols/countries.
- FOCI2020 verifies20?23 against the protocol filter, while warning that regular content censorship remains. Method41 draws recognition context from this work but needs its own cooperating transport/endpoint test.
- FOCI2025 Iranconsistencies describes HTTP/DNS behavior, not a blanket proof of methods24?30.
- DMAP2025 fingerprints parser ambiguity. Fingerprinting is not equivalent to application success or bypass.
- QUICSTEP2026 reports real China trials. Its January2026 publication date does not make its2024 scans current2026 observations; it establishes no Iranian success.
- RFCs define protocol semantics. They are never evidence that a tactic succeeds against a censor.
- Current post-February2026 effectiveness requires fresh field measurements. The supplied shutdown/community claims were not independently verified here and are not promoted to scientific or current evidence.

Structured records with source fingerprints, known dates, unknown counters and limitations: `research/EVIDENCE_RECORDS.json`. Full references: `research/RESEARCH_REFERENCES.md`.
