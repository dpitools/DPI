# MedoDPI debugging report — December 5, 2026

## 1. Executive summary

Nine confirmed defects were repaired in shared TLS parsing, TCP stream/evidence
handling, HTTP/2 state validation, cancellation/persistence, parser discovery and
57-method presentation. Focused failures were reproduced before their fixes.
The final executed Windows checks pass: 557 Go test entries, 11 frontend tests,
6 browser workflows, build/vet and bounded fuzzing. The app and Linux binaries
were rebuilt. Significant platform/endpoint criteria remain unverified.

## 2. Initial versus final condition

Baseline Go suite: 529 passing entries, zero failures. New regressions exposed
defects the baseline did not detect. Frontend baseline: 10 tests passing. Two
initial browser workflows failed stale 54-method assertions. Final: 557 passing
Go entries, 11 frontend tests and all 6 browser workflows passing. Counts include
Go subtests/fuzz seeds. Default cache/npm.ps1 permission failures were worked
around locally without changing system policy.

## 3. Confirmed defects

| ID | Severity | Repair |
| --- | --- | --- |
| MEDO-BUG-0001 | High | Empty TLS input is incomplete, with a diagnostic |
| MEDO-BUG-0002 | High | Reject empty SNI and ALPN extension vectors |
| MEDO-BUG-0003 | Medium | Keep distinct parser families out of incompatible UI selections |
| MEDO-BUG-0004 | Medium | Expose existing TCP research profiles and Method 41 recognition profiles |
| MEDO-BUG-0005 | Medium | Correct current UI/docs/browser assertions to 57 active methods |
| MEDO-BUG-0006 | High | Preserve known missing TCP tail ranges before observed FIN |
| MEDO-BUG-0007 | High | Propagate empty/malformed TCP evidence instead of complete parses |
| MEDO-BUG-0008 | High | Respect cancellation during result persistence |
| MEDO-BUG-0009 | High | Reject DATA outside an open HTTP/2 directional stream and initial SETTINGS ACK |

## 4. Root causes

Default-complete parser states and missing nested minimum lengths hid absent
data. Prefix-based UI matching confused unrelated protocol families. Catalogue
expansion omitted discovery/presentation updates. Reassembly ignored the FIN
data-end when calculating missing ranges. TCP consumers ignored packet decode
failures. SQLite transactions did not inherit run cancellation. HTTP/2 syntax
checks lacked directional stream opening/closure state.

## 5. Repairs and evidence

BUG_REGISTER.md contains per-defect reproduction, files, expected/actual behavior,
correction, regression and dependent tests. CHANGE_JOURNAL.md records sequence
and impact analysis. SOURCE_CHANGES.patch contains snapshot-based text changes.
No dependency or schema changes were made. Shared-engine fixes exercised their
packet/protocol/experiment consumers, followed by the complete available suite.

## 6. Regressions encountered

One source-freeze test failed after method42.go adopted shared cancellable
persistence. The intended source change was documented; only Method 42 was added
to that test's existing exception list. Stable identity checks and all other
unaffected baseline file hashes remain enforced. Direct real migration
cancellation coverage was added. Two stale browser counts were corrected from
54 to 57; they were pre-existing assumptions, not changed method identities.
No unexplained functional regression remains in executed checks.

## 7. Remaining issues

Ubuntu runtime is blocked by unavailable WSL access. Race tests are blocked by
CGO_ENABLED=0 and an unavailable C compiler. Active interception/server-response
lab execution and actual VPN tunnel lifecycle/path validation were not performed.
Methods 55–57 have explicit unsupported OS endpoint adapters. Every original
method variant, all hardware interfaces/offload cases and sustained performance
were not exhaustively verified. These are not silently marked passed.

## 8. All 57 active methods

Names below come from the actual registries. Every row has a passing real manager
subtest; individual test scope and limitations are in METHOD_TEST_MATRIX.md.
PARTIALLY_VERIFIED does not mean the complete historical network technique was
reproduced against a real DPI system.

<!-- BEGIN METHOD TABLE -->
| ID | Actual method name | Source file | Genuine implementation | Tests executed | Actual result | Remaining defect / limit |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | Out-of-window TCP sequence insertion | `internal/experiment/method01.go` | Simulation/selection | manager/01; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 02 | TTL-limited decoy injection | `internal/experiment/method02.go` | Simulation/selection | manager/02; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 03 | Corrupted TCP checksum insertion | `internal/experiment/method03.go` | Simulation/selection | manager/03; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 04 | Unsolicited TCP MD5 option | `internal/experiment/method04.go` | Simulation/selection | manager/04; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 05 | TCP Timestamp / PAWS rejection | `internal/experiment/method05.go` | Simulation/selection | manager/05; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 06 | In-order TCP data overlap | `internal/experiment/method06.go` | Simulation/selection | manager/06; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 07 | Tiny TLS-record boundary experiment | `internal/experiment/method07.go` | Simulation/selection | manager/07; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 08 | TCB creation with a false SYN | `internal/experiment/method08.go` | Simulation/selection | manager/08; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 09 | Resynchronization followed by desynchronization | `internal/experiment/method09.go` | Simulation/selection | manager/09; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 10 | TCB teardown with an insertion RST | `internal/experiment/method10.go` | Simulation/selection | manager/10; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 11 | TCB teardown plus TCB reversal | `internal/experiment/method11.go` | Simulation/selection | manager/11; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 12 | INTANG-style adaptive strategy selection | `internal/experiment/method12.go` | Simulation/selection | manager/12; adaptive-history/expiry/profile tests | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 13 | Simultaneous open plus injected RST | `internal/experiment/method13.go` | Simulation/selection | manager/13; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 14 | Simultaneous open with injected SYN load | `internal/experiment/method14.go` | Simulation/selection | manager/14; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 15 | Corrupted ACK in a SYN/ACK | `internal/experiment/method15.go` | Simulation/selection | manager/15; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 16 | Corrupted ACK followed by injected load | `internal/experiment/method16.go` | Simulation/selection | manager/16; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 17 | TCP window reduction by SYN/ACK editing | `internal/experiment/method17.go` | Simulation/selection | manager/17; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 18 | Triple Load | `internal/experiment/method18.go` | Simulation/selection | manager/18; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 19 | Null Flags | `internal/experiment/method19.go` | Simulation/selection | manager/19; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 20 | Innocuous Fingerprint injection | `internal/experiment/method20.go` | Simulation/selection | manager/20; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 21 | Double FIN packets | `internal/experiment/method21.go` | Simulation/selection | manager/21; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 22 | Nine ACKs | `internal/experiment/method22.go` | Simulation/selection | manager/22; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 23 | Nine induced RSTs (server-side variant) | `internal/experiment/method23.go` | Simulation/selection | manager/23; original behavior + invalid scale/trials | PARTIALLY_VERIFIED | Live method reproduction unvalidated |
| 24 | HTTP Request Smuggling — CL/TE Parser Differential | `internal/experiment/method24.go` | Offline method-specific setup/interpretation | manager/24; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 25 | Absolute-URI / Host Header Disagreement | `internal/experiment/method25.go` | Offline method-specific setup/interpretation | manager/25; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 26 | HTTP/1.0 Downgrade with Conflicting Host Interpretation | `internal/experiment/method26.go` | Offline method-specific setup/interpretation | manager/26; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 27 | HTTP/2 Cleartext / h2c Framing | `internal/experiment/method27.go` | Offline method-specific setup/interpretation | manager/27; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 28 | HTTP Delimiter and Line-Ending Ambiguity | `internal/experiment/method28.go` | Offline method-specific setup/interpretation | manager/28; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 29 | Deep DNS Compression-Pointer Chain | `internal/experiment/method29.go` | Offline method-specific setup/interpretation | manager/29; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 30 | DNS Header Flag and Record-Count Inconsistency | `internal/experiment/method30.go` | Offline method-specific setup/interpretation | manager/30; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 31 | QUIC ACK Frame Prefixing | `internal/experiment/method31.go` | Offline method-specific setup/interpretation | manager/31; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 32 | QUIC High-Offset Decoy CRYPTO Frame | `internal/experiment/method32.go` | Offline method-specific setup/interpretation | manager/32; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 33 | Multiple QUIC ClientHello Messages | `internal/experiment/method33.go` | Offline method-specific setup/interpretation | manager/33; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 34 | QUIC SNI Punycode-Style Confusion | `internal/experiment/method34.go` | Offline method-specific setup/interpretation | manager/34; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 35 | Selective Filtering of Suspected Incoming RST/FIN Responses | `internal/experiment/method35.go` | Offline method-specific setup/interpretation | manager/35; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 36 | Triple-SYN Sequence Manipulation | `internal/experiment/method36.go` | Offline method-specific setup/interpretation | manager/36; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 37 | TLS Sub-Header Fragmentation | `internal/experiment/method37.go` | Offline method-specific setup/interpretation | manager/37; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 38 | Mixed TLS Record Versions | `internal/experiment/method38.go` | Offline method-specific setup/interpretation | manager/38; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 39 | SNI-Adaptive TLS Fragmentation | `internal/experiment/method39.go` | Offline method-specific setup/interpretation | manager/39; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 40 | ClientHello Size Inflation | `internal/experiment/method40.go` | Offline method-specific setup/interpretation | manager/40; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 41 | Protocol-Preface Priming | `internal/experiment/method41.go` | Offline method-specific setup/interpretation | manager/41; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 42 | QUICstep Connection Migration | `internal/experiment/method42.go` | Local QUIC migration | manager/42; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 43 | DNS Forward-Pointer and Extended-Section Name Placement | `internal/experiment/method43.go` | Offline method-specific setup/interpretation | manager/43; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 44 | DNS Multi-Question and QDCOUNT Interpretation | `internal/experiment/method44.go` | Offline method-specific setup/interpretation | manager/44; protocol behavior + artifact/hash/persistence tests; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 45 | QUIC Reserved-Bit Interpretation | `internal/experiment/method45.go` | Offline method-specific setup/interpretation | manager/45; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 46 | QUIC CRYPTO Frame Fragmentation | `internal/experiment/method46.go` | Offline method-specific setup/interpretation | manager/46; protocol behavior + artifact/hash/persistence tests | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 47 | TCP Multi-Split and Segment-Reordering Analysis | `internal/experiment/method47.go` | Offline method-specific setup/interpretation | manager/47; all registered variants + invalid config | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 48 | IP Fragmentation and Reassembly Differential | `internal/experiment/method48.go` | Offline method-specific setup/interpretation | manager/48; all registered variants + invalid config | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 49 | IPv6 Extension-Header Interpretation Differential | `internal/experiment/method49.go` | Offline method-specific setup/interpretation | manager/49; all registered variants + invalid config | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 50 | UDP Length-Field and Datagram-Padding Differential | `internal/experiment/method50.go` | Offline method-specific setup/interpretation | manager/50; all registered variants + invalid config | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 51 | TLS Record Injection | `internal/experiment/method51.go` | Offline method-specific setup/interpretation | manager/51; all registered variants + invalid config; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 52 | TLS Record and Handshake Type/Length Manipulation | `internal/experiment/method52.go` | Offline method-specific setup/interpretation | manager/52; all registered variants + invalid config; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 53 | SNI Byte and Extension Structure Variations | `internal/experiment/method53.go` | Offline method-specific setup/interpretation | manager/53; all registered variants + invalid config; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 54 | HTTP Host-Header-Aware Segmentation | `internal/experiment/method54.go` | Offline method-specific setup/interpretation | manager/54; all registered variants + invalid config; disposable endpoint coverage | PARTIALLY_VERIFIED | Current field effectiveness unmeasured |
| 55 | TCP Urgent/OOB Data Interpretation Differential | `internal/experiment/method55.go` | Offline method-specific setup/interpretation | manager/55; all registered variants + invalid config | PARTIALLY_VERIFIED | OS endpoint adapter unsupported; offline coverage only |
| 56 | Client-Originated TCP SYN-Data Interpretation | `internal/experiment/method56.go` | Offline method-specific setup/interpretation | manager/56; all registered variants + invalid config | PARTIALLY_VERIFIED | OS endpoint adapter unsupported; offline coverage only |
| 57 | TCP MSS Advertisement and Peer Segmentation Analysis | `internal/experiment/method57.go` | Offline method-specific setup/interpretation | manager/57; all registered variants + invalid config | PARTIALLY_VERIFIED | OS endpoint adapter unsupported; offline coverage only |
<!-- END METHOD TABLE -->

## 9. Shared protocol engines

Ethernet, IPv4, IPv6, TCP, TCP reassembly, UDP, TLS, HTTP/1, HTTP/2, DNS and QUIC
each have independent status in PROTOCOL_PARSER_AUDIT.md. Tested fixtures and
consumer suites pass. Empty/incomplete/malformed evidence is conservative after
the repairs. Full protocol-stack conformance and all peer semantics are not
certified. Original simulator/endpoint/field evidence distinctions are retained.

## 10. Packet capture

Windows loopback interface discovery/start/stop and three controlled HTTP requests
were exercised through Chrome. Final archive: 19 records, no truncated records
in that archive, 3,003 bytes; complete boundaries/hash checked. This does not
establish zero backend loss. PCAP/PCAPNG import/export and retention regressions
pass. Physical/VPN adapters, sustained drops and wire/offload checks remain limited.

## 11. Experiment engine

Exactly 57 stable IDs resolve through one logical catalogue. All real manager
paths execute and persist structured results; all registered 47–57 variants run.
Invalid configurations/modes, history, hashes and storage cleanup are tested.
One running experiment per manager is the existing policy. Simulator/protocol/
QUIC cancellation while blocked on storage passes, repeated 20 times per branch.
Successful transaction commit defines the completion boundary.

## 12. Frontend and API

Type check, 11 unit tests, production bundle and 6 Chrome workflows pass. Covered
flows: passive capture/inspection, method catalogue/profile selection, 43–57
research runs, parser comparison, controlled DNS/TLS/HTTP/2/QUIC responses,
channel isolation, failed import preservation and VPN discovery. API/SSE tests
cover authentication, CSRF/Host/Origin, errors, pagination, cursors and shutdown.
Every possible UI interaction/browser is not verified.

## 13. Database and artifacts

No user database was deleted or replaced. Storage/migration/mirror/rollback tests
pass. A read-only online backup of one historical database was started with the
rebuilt backend: 17 experiment and 4 capture rows unchanged, integrity_check=ok.
That was a DB-only copy. Separate API/manager tests verify generated artifact
bytes/hashes/identity. Full-disk and power-loss durability remain untested.

## 14. VPN integration

Six existing provider entries were discovered; automated adapter/profile/
ownership tests pass. No actual VPN connect/disconnect, proxy, route or DNS
change was performed. Real inner/outer capture/path efficacy is unverified.

## 15. Security, reliability and performance

Existing localhost/security/strict decoding/secret-storage tests pass. No
credentials were written into these reports. Bounded TLS/IP/DNS/HTTP/QUIC/TCP
option fuzzing found no crash. Decoder benchmark: 4,501 ns/op, 21.11 MB/s,
5,987 B/op, 86 allocations/op for one fixture. No throughput improvement or
full security certification is claimed. See PERFORMANCE_AUDIT.md.

## 16. Windows results

Windows amd64, PowerShell, Go 1.27.4, Node 26.13.1, CGO disabled. Final commands
and exit codes are in REGRESSION_TEST_REPORT.md; logs and run-summary-20261205.json
provide machine-readable evidence. The rebuilt executable is bin/medodpi.exe
and production assets are embedded. Previous runtime files are backed up.

## 17. Ubuntu results

No Ubuntu runtime was available: Wsl/E_ACCESSDENIED. GOOS=linux/GOARCH=amd64
builds of the app and both agents passed. Cross-compilation does not verify
Ubuntu startup, capture permissions, namespaces, VPNs or actual packet delivery.

## 18. Regression summary

```text
Baseline passing test entries: 529
Baseline failing test entries: 0
Final passing test entries: 557 (includes subtests/fuzz seeds)
Final failing test entries: 0
Final skipped test entries: 0
Packages without standalone test files: 7
Frontend unit tests: 11 passed
Browser workflows: 6 passed
Targeted and affected-consumer suites: passed
Race commands: 2 blocked (exit 2, CGO unavailable)
Ubuntu runtime / privileged live experiments: blocked or not tested
```

## 19. Final source state

Git metadata was absent, so branch, staged state and git diff/status checks are
unavailable. No commit or push was performed. Source/docs snapshot:
milestones/pre-qa-repair-20261205-013833.zip. Runtime snapshot:
milestones/pre-qa-runtime-20261205-014928.zip. SOURCE_CHANGE_REVIEW.md lists all
modified/added source files; no source was deleted. Generated assets/binaries,
test logs/screenshots and dedicated test data were refreshed or added. Previous
user capture/history/profile/configuration files remain in place. Manifests,
lockfiles and registry JSON match the source snapshot byte for byte.

## 20. Final status

**PARTIALLY VERIFIED**

The nine repairs pass their regression/dependent tests and the available final
suite. Unavailable platforms, real VPN/kernel endpoints and exhaustive concurrency
coverage prevent a truthful FULLY VERIFIED or bug-free claim.
