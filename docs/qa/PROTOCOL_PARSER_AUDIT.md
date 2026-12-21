# Protocol parser audit

Status: PARTIALLY VERIFIED. All available protocol/packet/experiment suites
passed. Bounded fuzz runs supplement deterministic tests; they do not exhaust
the input space or prove real endpoint acceptance.

| Engine | Inspected / verified behavior | Remaining limitation |
| --- | --- | --- |
| Ethernet | Shared gopacket decoding, VLAN fields, raw byte preservation, truncated input tests | Every encapsulation/link type not certified |
| IPv4 | Header/total lengths, checksum, fragment identity/ranges/timeouts, malformed fixtures | Real fragmented endpoint delivery not tested |
| IPv6 | Fixed header, extension chains, fragment/atomic observations, unknown/truncated headers | Jumbograms, ESP/AH and every extension semantic unsupported/unverified |
| TCP | Headers/options, sequence arithmetic, handshake/window observations, malformed propagation | Kernel acceptance and full state authenticity unknown |
| Reassembly | Explicit policies, gaps/overlaps/bounds, FIN-tail correction | Endpoint overlap policy unmeasured |
| UDP | Declared/IP/capture lengths, padding, v4/v6 checksum distinctions and malformed variants | Real application acceptance and special jumbograms unsupported |
| TLS | Record/handshake reconstruction across boundaries, nested lengths, SNI/ALPN/versions, malformed specimens | Record framing alone is not session completion; empty vectors now rejected |
| HTTP/1 | Independent strict/reference/experimental framing, CL/TE, Host/absolute URI, chunking, delimiters and bounds | Directional trace lacks HEAD-response/actual EOF context |
| HTTP/2 | Preface, SETTINGS/HPACK/header continuation and frame validation; opening/closing DATA state correction | Full negotiated flow control, every stream transition and peer context not certified |
| DNS | Header counts, all sections, bounded labels/pointer loops/depth, common RDATA/EDNS, actual reference parser | Not every RR semantic; no public resolver efficacy claim |
| QUIC | QUICv1 Initial authentication with RFC vectors, bounded frame/CRYPTO reconstruction, gaps/conflicts, local migration | Arbitrary protected QUIC traffic cannot be decoded without context; path change alone is not migration proof |

## Primary references checked for these repairs

Access date: December 5, 2026. These sources establish protocol constraints;
none establishes MedoDPI method identities, current ISP behavior or endpoint
success. No source code was borrowed. Historic research dates are not current
network measurements.

| Source / exact URL | Organization / authors / publication | Status and supported repair | Does not establish |
| --- | --- | --- | --- |
| Transport Layer Security (TLS) Extensions: Extension Definitions — https://www.rfc-editor.org/rfc/rfc6066.html | IETF; D. Eastlake 3rd; January 2011 | Standards Track RFC; section 3 nonempty ServerNameList, 0002 | Certificate validity or endpoint acceptance |
| Transport Layer Security (TLS) Application-Layer Protocol Negotiation Extension — https://www.rfc-editor.org/rfc/rfc7301.html | IETF; S. Friedl, A. Popov, A. Langley, E. Stephan; July 2014 | Standards Track RFC; section 3.1 nonempty protocol vector, 0002 | Actual negotiated protocol or successful TLS transaction |
| HTTP/2 — https://www.rfc-editor.org/rfc/rfc9113.html | IETF; M. Thomson and C. Benfield, editors; June 2022 | Standards Track RFC, obsoletes 7540/8740; sections 3.4, 5.1, 6.1 and 8.1 support directional frame/state checks, 0009 | Full peer/flow-control implementation or server acceptance |

RFC text and available RFC Editor information pages were consulted. Exhaustive
errata review and all related standards updates were not performed. These are
published RFCs, not Internet-Drafts. Existing method research references remain
as supplied; no Methods 58+ literature discovery or new catalogue entry was made.

Fuzz execution evidence: TLS 87,258; IP 165,931; DNS 79,509; initial HTTP 145,013;
QUIC 131,986; TCP options 72,919; final HTTP after state repair 62,135. Each run
used `-fuzztime=5s -parallel=2`; no crashing input was found or deleted.
