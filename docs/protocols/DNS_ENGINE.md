# Shared DNS engine

The engine is `internal/protocol/dnsengine`. `Analyze(input []byte, profile, transport string)` returns `differential.Result`. Transport is `udp` or `tcp`; the latter consumes two-byte DNS-over-TCP lengths and supports multiple messages. `Case(29/30, variant)`, `Profiles()` and the context-aware `Adapter` are shared with the experiment engine.

The native parser reads the transaction ID, flags, all four advertised record counts, questions and resource records. It preserves raw RDATA hex while decoding A, AAAA, NS, CNAME, PTR, MX, SOA, TXT and EDNS OPT metadata. Unknown RR types remain raw records. AD/CD are recognized as defined flags; they are not incorrectly rejected as reserved. The remaining reserved Z bit is reported distinctly. EDNS UDP size, version, extended response-code bits, DNSSEC OK and options are recorded.

| Profile | Implementation | Behavior |
|---|---|---|
| `strict` | Native bounded parser v1 | Backward compression pointers beyond the DNS header, 32-pointer maximum, reserved Z rejection, exact counts and RDATA structure |
| `reference` | Actual gopacket `layers.DNS` v1.1.19 | Independent library parsing with framing/count preflight and a protected third-party decoder boundary |
| `experimental` | Named native parser policy v1 | Forward pointers and Z flag tolerated; loop/offset/length checks retained; maximum 128 pointers |

All profiles retain input bounds and record limits. Maximum input is 1 MiB for a TCP batch, maximum DNS message 65,535 bytes, maximum batch 64 messages and maximum advertised combined records 2,048. Native names have a 255-octet expanded-wire-name limit, loop detection, invalid-pointer checks and a 512-operation name limit. Pointer provenance is retained up to 4,096 references/message with explicit truncation metadata. Report offsets are artifact-relative, including DNS-over-TCP framing.

The `reference` preflight walks only encoded record extents; semantic parsing remains independent. Fuzzing reproduced an out-of-bounds panic in gopacket's direct `DNSResourceRecord.decode` call for a truncated resource record. The adapter now validates record envelopes before invoking the library and contains any remaining third-party decoder panic as an explicit parser failure. The original failing input remains in `internal/protocol/dnsengine/testdata/fuzz/FuzzDNSParsers/fc300400d75927c6` and runs as an automatic regression case.

| Entry | Artifact / variants | Actual result |
|---|---|---|
| 29 | Default: query with a valid backward pointer chain through 40 additional TXT-record owner names; variant 1: baseline; 2: pointer loop; 3: invalid pointer; 4–10: progressively deeper chains | Strict resource policy rejects depth above 32; actual reference and experimental parsers decode the tested 40-deep chain. Loop/out-of-range examples fail safely |
| 30 | Default: advertised answers missing; variant 1: baseline; 2: legal TC flag; 3: reserved Z flag | Count mismatch fails. TC is legal and receives a warning. Z differs between strict and permissive policies. AD/CD remain accepted |

The controlled UDP integration test starts an ephemeral loopback resolver test service using `golang.org/x/net/dns/dnsmessage`, sends the unmodified baseline, and verifies the returned transaction ID, original question and `127.0.0.1` A answer. This is actual local UDP endpoint evidence for that test service only. Deep-pointer and flag/count artifacts also have local UDP/TCP resolver observations through the experiment manager. The 40-deep query preserves one IN A question and uses additional TXT names for the chain; the named x/net resolver response is measured independently. Compatibility with public resolvers or a deployed DNS censor remains unmeasured.

Validation executed: package unit/integration tests and seed regressions pass. After the reproduced library panic was repaired, 15 seconds of fuzzing passed 289,227 inputs. Fuzzing is bounded to 65,535-byte cases and includes both UDP and TCP envelopes and all three profiles. No DNS requests were sent to an external resolver.

References for protocol structure: RFC 1035, RFC 6891, RFC 7766 and RFC 4035. Parser acceptance is distinct from a correct resolver answer and from measured censorship resistance.


Disposable endpoint adapters are implemented in `internal/experiment/local_dns.go` and used by the existing experiment manager's `local-endpoint` mode. Both UDP and TCP bind only `127.0.0.1:0`, serve fixed `example.test` and `endpoint.test` A answers, return explicit FORMERR for rejected inputs and never forward queries. Exact response hashes, question, transaction ID and returned A answer are verified. Cancellation closes the listener and connected sockets; TCP handlers are capped at four.

For the updated default Method 29 **query**, the actual named x/net resolver rejects the 40-deep Additional TXT name chain because `dnsmessage.Name.unpack` caps compression pointers at ten. This differs from the offline gopacket acceptance and native strict limit of 32. The observed FORMERR is an endpoint result for that parser version, not universal resolver behavior. Method 30 missing-record candidates return FORMERR; its reserved-Z variant is accepted by this specific resolver test service while the strict native parser rejects it. Tests exercise those distinctions for UDP and TCP.

The disposable resolver reply handler also passed 248,046 fuzz executions in ten seconds. Repeated endpoint tests exercise listener lifecycle and goroutine release. Protocol-structure PCAPs generated elsewhere remain synthetic unless captured independently from these real exchanges.
