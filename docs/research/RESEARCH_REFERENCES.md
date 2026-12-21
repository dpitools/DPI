# Primary research and protocol references

Primary PDFs/pages were retrieved and inspected2026-12-04. This date is not a field test date. Metadata-only searches were used to locate sources; source conclusions below use the primary text.

## IMC2017: Your State is Not Mine: A Closer Look at Evading Stateful Internet Censorship

Authors: Zhongjie Wang, Yue Cao, Zhiyun Qian, Chengyu Song, Srikanth V. Krishnamurthy.
Publication: 2017-11. Historical measurement period: 2017 study; exact trial dates not transcribed here.
Primary source: https://www.cs.ucr.edu/~zhiyunq/pub/imc17_censorship_tcp.pdf.
Inspected evidence: Abstract, state/TCB study and INTANG discussion; primary PDF retrieved 2026-12-04.
Limitations: Historical China/path/protocol results; does not validate the current simplified model or 2026 networks. Tiny TLS-record Iran claims are not established by this paper.
Local primary artifact: `source-intang2017.pdf`; SHA-256 `14148ebf6f56cae01a20631a1b91a401db5332a7f33fb8e6d5a69f5cafc381dd`.

## SIGCOMM2020: Come as You Are: Helping Unmodified Clients Bypass Censorship with Server-side Evasion

Authors: Kevin Bock, George Hughey, Louis-Henri Merino, Tania Arya, Daniel Liscinsky, Regina Pogosian, Dave Levin.
Publication: 2020-08. Historical measurement period: Five-month study before SIGCOMM2020; exact per-run dates not transcribed.
Primary source: https://www.cs.umd.edu/~dml/papers/geneva_sigcomm20.pdf.
Inspected evidence: Methodology ?4 and Table2 / ?5; retrieved 2026-12-04.
Limitations: Table2 separates countries/protocols: Iran window reduction reported for HTTP/HTTPS; Triple Load and Null Flags reported for Kazakhstan HTTP. A percentage for China FTP is not an Iran HTTPS result.
Local primary artifact: `source-geneva2020.pdf`; SHA-256 `652a76eb45814626d63056844e046087e3f8d8d90e217b54ad5d0d43d606752d`.

## FOCI2020-IRAN: Detecting and Evading Censorship-in-Depth: A Case Study of Iran’s Protocol Whitelister

Authors: Kevin Bock, Yair Fax, Kyle Reese, Jasraj Singh, Dave Levin.
Publication: 2020-08. Historical measurement period: 2020 study; exact per-run dates not provided in this extraction.
Primary source: https://www.usenix.org/conference/foci20/presentation/bock.
Inspected evidence: ?3 methodology, ?4 fingerprints, ?5.3 and explicit protocol-filter-only caveat; official page and PDF retrieved 2026-12-04.
Limitations: Methods20?23 target the distinct protocol filter, not ordinary DPI censorship. Relation to41 is protocol-recognition context, not validation of a new cooperating transport. ?5.3 reports historical100% but does not publish per-trial counts in this record; counts remain null.
Local primary artifact: `source-iran2020.pdf`; SHA-256 `0dbbe3796447ccd359d2c6064adb11c906f153a127a6cf8448368a564e53a5eb`.

## FOCI2025-IRAN: I(ra)nconsistencies: Novel Insights into Iran’s Censorship

Authors: Felix Lange, Niklas Niere, Jonathan von Niessen, Dennis Suermann, Nico Heitmann, Juraj Somorovsky.
Publication: 2025. Historical measurement period: DNS April2024; HTTP August2024.
Primary source: https://petsymposium.org/foci/2025/foci-2025-0002.pdf.
Inspected evidence: Methodology ?2, dates ?3 and findings ?3; retrieved 2026-12-04.
Limitations: Related parser/interference context only. Findings on headers, version parsing, ports and static injected DNS do not validate arbitrary CL/TE smuggling, compression-chain tactics or this implementation.
Local primary artifact: `source-iran2025.pdf`; SHA-256 `81b4c94e955762e21c690694df32e1a27f05c650d14fdf08f3f835430f69063d`.

## DMAP2025: Fingerprinting Deep Packet Inspection Devices by Their Ambiguities

Authors: Diwen Xue, Armin Huremagic, Wayne Wang, Ram Sundara Raman, Roya Ensafi.
Publication: 2025-10. Historical measurement period: Measurements began early February2025.
Primary source: https://arxiv.org/html/2509.09081.
Inspected evidence: Abstract, introduction, remote measurement methodology; arXiv text and PDF retrieved2026-12-04. DOI10.1145/3719027.3765145.
Limitations: Fingerprint diversity is not a successful censorship-evasion or endpoint-application result. Does not support copying empirical success among catalogue entries.
Local primary artifact: `source-ambiguitiespdf.pdf`; SHA-256 `4cd8a8894485caeb4609ab7998fbba3924ed474f7fe4bbbd7e77030044c33300`.

## QUICSTEP2026: QUICstep: Evaluating connection migration based QUIC censorship circumvention

Authors: Seungju Lee, Mona Wang, Watson Jia, Qiang Wu, Henry Birge-Lee, Liang Wang, Prateek Mittal.
Publication: 2026-01. Historical measurement period: Compatibility scan August3?November13,2024; exact ?4.3 censorship trial dates not specified here.
Primary source: https://petsymposium.org/popets/2026/popets-2026-0014.pdf.
Inspected evidence: ?4.2 measurement dates and ?4.3.1?4.3.3 country-specific observations, ?2 migration requirements; retrieved2026-12-04. DOI10.56553/popets-2026-0014.
Limitations: No Iran-specific success established.50 is the explicitly described controlled fetch sequence, not a total success count for all study conditions. Availability requires a migration-capable server, an uncensored handshake channel, authenticated path validation and application continuity. No such result has been produced by MedoDPI.
Local primary artifact: `source-quicsteppdf.pdf`; SHA-256 `863b9f562b5e04539e6dfe77535cd75d8473538d1904d645d85e645f5e689fec`.

## Protocol standards

- RFC9112: https://www.rfc-editor.org/rfc/rfc9112.html ? HTTP/1.1 framing, request smuggling considerations and parsing.
- RFC9113: https://www.rfc-editor.org/rfc/rfc9113.html ? HTTP/2 frames.
- RFC1035: https://www.rfc-editor.org/rfc/rfc1035.html ? DNS records and compression.
- RFC8446: https://www.rfc-editor.org/rfc/rfc8446.html ? TLS records, ClientHello, extensions.
- RFC9000: https://www.rfc-editor.org/rfc/rfc9000.html ? QUIC transport, frames and path validation.
- RFC9001: https://www.rfc-editor.org/rfc/rfc9001.html ? QUIC key derivation, header protection and authenticated Initial packets.
- RFC9293: https://www.rfc-editor.org/rfc/rfc9293.html ? TCP semantics.
- RFC5891: https://www.rfc-editor.org/rfc/rfc5891.html ? IDNA protocol.

The RFC text copies are protocol references and contain no censor-success claims.

## Source-attribution gaps

The third specification supplies names24?42 but no complete per-technique bibliography. Exact positive Iranian CL/TE, DNS-chain, advanced QUIC, triple-SYN and TLS-variant claims were not established merely from the supplied names. Those claims remain UNVERIFIED pending exact primary attribution and current measurements. New code can still test the stated protocol hypothesis and store its actual offline result.

Search connector transport was unavailable during this audit; direct HTTPS retrieval of the primary publisher/author sources succeeded. Some arXiv metadata searches timed out. The local MiKTeX pdftotext wrapper emitted an out-of-workspace log-access warning, but the extracted text files were written and inspected. No user system configuration was changed to suppress it.
