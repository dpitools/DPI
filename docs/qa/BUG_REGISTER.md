# Confirmed bug register

Date: December 5, 2026. All nine repairs are VERIFIED in the executed Windows
scope: focused regression and relevant dependent tests passed. Whole-application
status remains PARTIALLY VERIFIED. Exact changes are in SOURCE_CHANGES.patch.
No claim is made that every possible defect has been found.

## MEDO-BUG-0001 — Empty TLS input reported complete

- Severity: High. Subsystem: shared TLS framing. Platforms: shared Go code.
- File/function: internal/packet/tls_analysis.go, AnalyzeTLS.
- Affected: TLS parser API, Method 07 and TLS Methods 37–40, 51–53 consumers.
- Reproduction: TestEmptyTLSInputIsNotComplete; before repair, Complete=true,
  zero records, errors and warnings for nil input. Targeted command exited 1.
- Root cause: default Complete=true and an empty loop left that state untouched.
- Fix: return incomplete with an explicit absence-of-record-bytes warning.
- Regression/dependents: packet, all protocol and experiment tests PASS; TLS
  fuzzing PASS (87,258 executions). Nonempty valid fixtures remain accepted.
- Remaining limit: record framing is not proof of TLS session completion.
- Status: VERIFIED.

## MEDO-BUG-0002 — Empty SNI and ALPN vectors accepted

- Severity: High. Subsystem: shared ClientHello parser.
- File/function: internal/packet/tls_analysis.go, ParseClientHello.
- Affected: TLS and QUIC ClientHello consumers, including 07, 31–34, 37–40,
  45–46 and 51–53. Platforms: shared Go code.
- Reproduction: TestClientHelloRejectsEmptyExtensionLists/SNI and /ALPN replace
  a valid fixture's extension with a correctly enclosed empty list; both were
  accepted before repair. Targeted command exited 1.
- Root cause: only vector length equality was checked; minimum size was absent.
- Fix: enforce nonempty server-name and protocol-name list framing; preserve
  valid legacy ClientHello with no extensions.
- Standards basis: RFC 6066 section 3 and RFC 7301 section 3.1. References are
  recorded in PROTOCOL_PARSER_AUDIT.md. No external implementation was copied.
- Focused/dependent result: packet, protocol and experiment suites PASS; normal
  TLS/QUIC fixtures and local endpoints PASS; final full suite PASS.
- Remaining limit: structural parse does not establish certificate/name trust.
- Status: VERIFIED.

## MEDO-BUG-0003 — Incompatible parser families offered by frontend

- Severity: Medium. Subsystem: research UI. Platform: browser, shared frontend.
- File/function: ResearchTools.tsx, supportsProtocol.
- Symptom: HTTP selected HTTP-STREAM profiles; IP selected IPV6. New TCP
  research profiles would similarly have leaked into generic TCP selection.
- Reproduction: ResearchTools.test.tsx added reverse-family assertions; the
  existing prefix matcher returned true and the frontend test exited 1.
- Root cause: startsWith(protocol) treated distinct families as versions.
- Fix: match exact families or slash-delimited versions, plus explicit h2c.
- Coverage: unit checks for both directions, HTTP versions/h2c and distinct
  TCP families; 11 frontend tests and 6 real browser workflows PASS.
- Remaining limit: this is profile availability, not parser equivalence.
- Status: VERIFIED.

## MEDO-BUG-0004 — Active method profiles absent from discovery/UI

- Severity: Medium. Subsystem: API profile inventory and method inspector.
- Files/functions: server/research.go parserProfiles; ResearchTools.tsx primary
  family selection. Affected: 41, 55, 56, 57.
- Reproduction: TestTCPResearchProfilesAreDiscoverableAndExecutable found zero
  TCP-URG profiles; command exited 1. Method 41 searched Application/TCP while
  its actual engine/profile family is RECOGNITION.
- Root cause: catalogue expansion had not updated profile discovery/selection.
- Fix: publish each existing pair of TCP research profiles and map Method 41
  to its existing recognition engine. No parser or method identity was invented.
- Coverage: discoverable profiles validate and reach actual engine; browser
  chooses and executes one named profile for each of 55–57 and discovers 41.
- Targeted, API-dependent and final tests PASS.
- Remaining limit: 55–57 have no verified OS endpoint adapter.
- Status: VERIFIED.

## MEDO-BUG-0005 — Current UI/docs/tests still described 54 active methods

- Severity: Medium. Affected: catalogue presentation and browser coverage.
- Files: Research.tsx, README.md, historical expansion report notice,
  browser.spec.ts, research.spec.ts and methods57.spec.ts.
- Reproduction: rendered registry notice said 55 was reserved; unit test failed.
  Real browser tests expected 54 rows and observed 57 (two failed workflows).
- Root cause: stale 54-method expansion assumptions after the active registry
  and method55.go–method57.go had already been implemented.
- Fix: correct current presentation to 57 and actual identities; identify the
  older report as historical; require exactly 57 in browser assertions.
- Coverage: static notice regression, structural catalogue test, all 57 manager
  paths and browser catalogue/TCP method workflows PASS. IDs/names unchanged.
- Remaining limit: historical baseline artifacts intentionally retain old data.
- Status: VERIFIED.

## MEDO-BUG-0006 — Known missing TCP tail concealed before FIN

- Severity: High. Subsystem: shared TCP stream reconstruction.
- Files/functions: flow/tracker.go Add/SnapshotHeaders/Stream;
  experiment/expansion_shared.go and tcp_research.go stream consumers.
- Affected: capture streams and TCP-dependent simulations/methods 35–36,
  47, 54–57. Platforms: shared Go code.
- Reproduction: observed handshake, optional ABCD prefix, FIN four bytes beyond
  observed data; prior stream reported Gaps=0. Empty prefix was also concealed.
  TestStreamPreservesMissingBytesBeforeObservedFIN exited 1.
- Root cause: reconstruction extent used only captured payload, ignoring the
  FIN's observed sequence-space end; consumers skipped zero-byte gap streams.
- Fix: retain first observed FIN data-end sequence, clone it in snapshots and
  include the bounded missing range; retain empty streams with gap/truncation
  evidence. Never fill absent bytes. Existing first/last policy remains explicit.
- Coverage: both overlap policies, no prefix, prefix, sequence wraparound, later
  gap filling, snapshots, five protocol-family consumers. Focused and dependent
  flow/capture/packet/experiment tests PASS; final full suite PASS.
- Remaining limit: forged/conflicting FIN acceptance is not established by a
  passive observer; captures without observed boundaries remain incomplete evidence.
- Status: VERIFIED.

## MEDO-BUG-0007 — Empty/malformed TCP evidence marked as complete

- Severity: High. Files: experiment/advanced.go and expansion_shared.go.
- Functions: AnalyzeProtocol generic TCP observer, tcpStreamInterpret.
- Affected: generic TCP comparison, 35–36, 47 and HTTP-stream consumers (54).
- Reproduction: empty PCAP or a valid prefix followed by a captured truncated
  TCP header; shared observer and stream policies reported Complete=true.
  TestTCPParsersRejectEmptyAndMalformedCaptureEvidence exited 1.
- Root cause: a successful PCAP iteration/one retained stream was treated as a
  complete observation without propagating packet framing/option failures.
- Fix: preserve raw report and propagate truncation, decoder and option errors;
  reject an absence of TCP observations. Does not reject a packet solely for
  an offload-suspected checksum or fabricate replacement stream bytes.
- Coverage: empty/malformed specimens under shared/first/last policies;
  dependent experiment and final full suites PASS.
- Remaining limit: supported observer profiles remain hypotheses.
- Status: VERIFIED.

## MEDO-BUG-0008 — Cancellation during persistence saved non-cancelled outcome

- Severity: High. Affected: all 57 manager paths; shared SQLite storage callers.
- Files: storage/sqlite.go; experiment/manager.go, advanced.go, method42.go.
- Reproduction: reserve SQLite's sole connection, run Method 24 through one
  complete trial, wait for its storage stage, cancel, release connection. Prior
  outcome/classification remained PARSER_DIFFERENCE_DETECTED and assessment
  INVALID_INPUT, with the run saved despite cancellation. Test command exited 1.
- Root cause: DB.Begin/Exec ignored the experiment context; result classification
  was finalized before blocking on connection acquisition.
- Fix: compatible PutBatchContext using BeginTx/ExecContext; shared manager
  persistence treats successful commit as completion boundary. Aborted runs
  save CANCELLED partial evidence under an independent five-second context.
  Save failure remains an error. Existing PutBatch retains background behavior.
- Coverage: actual simulator (03), protocol (24), and disposable QUIC migration
  (42) runners; restored SQLite state; cancelled write with no partial rows;
  subsequent write recovery. Three-runner regression repeated 20 times PASS.
  Storage, experiment and complete final suites PASS.
- Test compatibility: the old baseline source-hash test flagged method42.go.
  That was a NEWLY_INTRODUCED source-freeze failure, explained by this required
  call-site change. Only 42 was added to its documented exception list; all
  identity assertions and unaffected-file hashes remain checked. Actual 42
  cancellation coverage replaced reliance on an unchanged source hash.
- Remaining limit: race detector unavailable; cannot guarantee every schedule.
- Status: VERIFIED.

## MEDO-BUG-0009 — HTTP/2 directional stream lifecycle violations accepted

- Severity: High. Subsystem: shared HTTP/2 parser, including Method 27.
- File/function: protocol/httpengine/h2.go, analyzeH2.
- Reproduction: SETTINGS followed by DATA without HEADERS; DATA after END_STREAM
  or RST_STREAM; initial SETTINGS ACK. All four were Complete=true before repair.
  TestH2RejectsDATAOutsideOpenDirectionalStream exited 1.
- Root cause: frame syntax was validated without directional stream closure/
  opening state, and the connection preface allowed an ACK-only first SETTINGS.
- Fix: require initial non-ACK SETTINGS, an opened header stream for DATA, and
  preserve directional closure. Defer HEADERS END_STREAM closure until its
  legal CONTINUATION completes, avoiding a regression in fragmented headers.
- Coverage: four invalid cases plus valid HEADERS/DATA and END_STREAM followed
  by CONTINUATION controls; HTTP engine, experiment, full/browser suites PASS.
  HTTP fuzzing repeated after fix: 62,135 executions, PASS.
- Remaining limit: directional bounded parser is not a full negotiated HTTP/2
  connection or flow-control implementation.
- Status: VERIFIED.
