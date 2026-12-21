# Methods 47–55 implementation report

> Historical report for the 54-method expansion checkpoint. Its statements about
> a reserved Method 55 are superseded by `ADD METHOD 55 56 57.txt`, the current
> 57-entry registry and [the current QA report](../qa/FINAL_DEBUGGING_REPORT.md).
> Methods 55–57 are active and have numbered implementations. The original
> checkpoint evidence below is retained as history.

Local verification date: 2026-12-05. Platform: Windows/amd64, Go 1.27.4.

## 1. Summary

The active catalogue contains IDs 01–54. Eight separate method files, builders,
configurable specimen matrices, method observations and behavioral tests were
added. Existing method identities and numbered implementations are preserved.
Method 55 remains reserved and cannot execute. There is no `method55.go`.

All eight execute through the existing manager, bounded protocol comparison,
baseline/candidate artifact storage, trial history, assessment and SQLite JSON
records. Frontend metadata and filters load the same server catalogue. The
embedded frontend and Windows executable are rebuilt for `start.cmd`. The Linux
amd64 binary is also rebuilt; this is cross-compilation, not Linux runtime validation.

These are implemented offline research experiments. Controlled loopback HTTP
and TLS tests are separately available where described below. No current
censorship bypass, arbitrary-target packet transformation, or Linux interception
support is claimed.

## 2. Gap audit

See [EXPANSION_GAP_AUDIT.md](EXPANSION_GAP_AUDIT.md). All 46 existing files already
existed; there was no need to extract or replace original implementations.
TCP flow reconstruction, TLS records/handshakes, HTTP parsing, QUIC CRYPTO,
artifact persistence and disposable endpoints were reused. The new bounded
`internal/protocol/networkengine` supplies missing IP-fragment grouping, IPv6
extension-chain diagnostics and UDP boundary/checksum interpretation.

Integration repairs include the catalogue bound, the old open-ended QUIC ID
test, protocol-specific profile validation, frontend profile selection for
HTTP-STREAM, accessible variant controls, and an explicit packet-count bound
before TCP fixture allocation. TLS parsing now retains raw SNI and name entries,
including partial metadata on structural errors, and rejects unsupported
handshake message types. Fragment validation propagates truncated IP framing
into group completeness so shortened fragments cannot appear reconstructed.

## 3. Methods 47–54: eight implementation records

### 47 — TCP Multi-Split and Segment-Reordering Analysis

- Source: `internal/experiment/method47.go`.
- Implementation: sequence-identified synthetic segments; separately retained
  arrival order; shared first/last reconstruction and emulator observations;
  multiple independently keyed flows. Preserved PCAPs retain original bytes.
- Shared engines: TCP tracker, sequence arithmetic, packet decoder, emulator,
  differential comparison and manager.
- Configuration: Variant 0–8; SegmentSize, Payload or custom application bytes,
  Seq/Ack and named TCP profiles.
- Subtests: contiguous, split, reverse arrival, duplicate, retransmission,
  internal gap, conflicting overlap, mixed synthetic decoy/control, two flows.
- Executed tests: `Test47SegmentationOrderingGapsAndPolicyConflicts`, every
  variant through manager/SQLite, invalid configurations and cancellation.
- Result: contiguous split/reordered bytes agree; gaps remain incomplete;
  conflicting policies differ; two flows remain separate.
- Limits: synthetic/control provenance is explicit. No raw TCP endpoint
  injection or real endpoint acceptance is measured for this method.

### 48 — IP Fragmentation and Reassembly Differential

- Source: `internal/experiment/method48.go`.
- Implementation: IPv4 and IPv6 fragment fixtures; bounded groups keyed by IP
  version/source/destination/protocol/identification; offsets, arrival IDs,
  duplicate/conflict counters, missing ranges, final-boundary state and timeout.
- Shared engines: networkengine, Ethernet PCAP reader, comparison and manager.
- Configuration: Protocol `ipv4`/`ipv6`, Variant 0–9, or exact Ethernet PCAP.
- Subtests: unfragmented/atomic control, complete, reverse, duplicate, missing,
  truncated, invalid aligned length, conflicting overlap, delayed fragment,
  alternate IP version.
- Executed tests: `Test48IPv4IPv6FragmentReassembly`, shared fragment tests,
  imported-input validation and every variant through manager/SQLite.
- Result: complete ordered/reordered groups reconstruct the expected bytes;
  missing, invalid, conflicting and expired groups produce no complete datagram.
- Limits: strict policy rejects all overlaps, including duplicates; the named
  alternate policy permits identical duplicates but still refuses conflicting
  reconstruction. Timeout uses capture timestamps with a fixed 30-second model.
  No kernel-specific reassembly or raw fragment endpoint test is claimed.

### 49 — IPv6 Extension-Header Interpretation Differential

- Source: `internal/experiment/method49.go`.
- Implementation: bounded fixed-header/Next-Header traversal with offsets,
  lengths, sequence, upper-layer identification, atomic classification, malformed
  and unsupported diagnostics. Noninitial fragment payload is opaque.
- Shared engines: networkengine, PCAP and comparison.
- Configuration: Variant 0–10 or exact Ethernet PCAP.
- Subtests: no extensions, Hop-by-Hop, Destination Options, routing recognition,
  fragment, atomic fragment, combined chains, unknown protocol, invalid length,
  truncation and misplaced Hop-by-Hop.
- Executed tests: `Test49ExtensionChainsAndAtomicFragments`, short-input and
  fuzz tests, and every variant through manager/SQLite.
- Result: supported chains identify their boundaries; malformed, truncated or
  unknown chains remain rejected/unsupported rather than claiming acceptance.
- Limits: policies share a parser implementation; they are not independently
  measured middleboxes. ESP/AH and jumbograms are unsupported. No endpoint
  reachability or firewall-evasion experiment is performed.

### 50 — UDP Length-Field and Datagram-Padding Differential

- Source: `internal/experiment/method50.go`.
- Implementation: declared UDP length, available IP payload, captured IP bytes,
  UDP trailing bytes and Ethernet/IP trailing bytes remain separate. IPv4/IPv6
  pseudoheader checksums and omitted/invalid-zero cases are reported. The
  capture-boundary observer intentionally differs from the declared-boundary
  parser when extra UDP bytes exist.
- Shared engines: networkengine, checksum and PCAP utilities, comparison.
- Configuration: Protocol `ipv4`/`ipv6`, Variant 0–10, or exact Ethernet PCAP.
- Subtests: v4/v6 controls, short/long declarations, capture mismatch/truncation,
  padding, bad checksum, zero/undersized length and zero checksum interpretation.
- Executed tests: `Test50UDPDeclaredCapturedPaddingAndChecksums`, network fuzz,
  invalid-input paths and every variant through manager/SQLite.
- Result: checksum-valid controls parse; long/truncated/invalid forms remain
  incomplete. Short declarations preserve extra bytes as trailing data. Padding
  cannot repair missing IP/UDP bytes.
- Limits: IPv6 jumbograms and raw datagram endpoint injection are unsupported.
  Parser completion is not a UDP application transaction or endpoint receipt.

### 51 — TLS Record Injection

- Source: `internal/experiment/method51.go`.
- Implementation: inserted record sequences over shared TCP reconstruction;
  original records, types, order and handshake framing are retained. Separate
  state diagnostics avoid equating syntax with a completed TLS connection.
- Shared engines: TCP tracker, packet TLS engine, differential comparison and
  disposable Go crypto/tls endpoint.
- Configuration: Variant 0–7, Hostname, SegmentSize, offline profiles; confirmed
  local-endpoint mode uses the endpoint's real ClientHello and certificate.
- Subtests: control, warning alert before hello, alert within fragmented hello,
  CCS before hello, alert after hello, incomplete record, invalid length and
  pre-handshake application data.
- Executed tests: `Test51And52TLSFramingAndHandshakeState`, all variants through
  manager/SQLite, real loopback control and endpoint assertions.
- Result: interruptions/incomplete records are identified; inserted record
  legality is explicitly conditional on TLS version and handshake state.
- Limits: offline state diagnostics are conservative observations, not a full
  TLS state-machine implementation. Endpoint versions/outcomes are separate;
  no field measurement is inferred from the 2025 research paper.

### 52 — TLS Record and Handshake Type/Length Manipulation

- Source: `internal/experiment/method52.go`.
- Implementation: independent record/handshake type and nested-length mutations,
  TCP reconstruction, cross-record handshake parsing and exact raw artifacts.
- Shared engines: shared TLS parser, TCP tracker and disposable TLS endpoint.
- Configuration: Variant 0–10; SegmentSize, offline profiles or confirmed local
  endpoint. Version-field variants remain assigned to Method 38.
- Subtests: record control, long/short declaration, incomplete header, multiple
  messages, handshake size mismatch/truncation, unexpected type, cross-record
  handshake, invalid nested extension length and unsupported record type.
- Executed tests: `Test51And52TLSFramingAndHandshakeState`, real loopback control,
  measured rejected record type, manager/SQLite, invalid config and fuzz seeds.
- Result: malformed/incomplete frames never become complete handshakes; a
  valid cross-record hello reconstructs with both source record indices.
- Limits: this is plaintext metadata analysis, not arbitrary encrypted TLS
  decryption. Mutating real handshake transcripts can cause rejection, which
  is recorded rather than reported as compatible.

### 53 — SNI Byte and Extension Structure Variations

- Source: `internal/experiment/method53.go`.
- Implementation: raw hostname bytes, name types/offsets/lengths, extension
  structures and separately normalized/validated hostnames; partial metadata
  survives parser errors. Loopback mode changes the real client's SNI extension
  while preserving its other handshake fields.
- Shared engines: TLS ClientHello parser/builder, TCP tracker, x/net/idna,
  comparison and disposable TLS endpoint.
- Configuration: Variant 0–13; Hostname, SegmentSize, named TLS profiles or
  confirmed local endpoint. Every variant has a distinct specimen identity.
- Subtests: ASCII, Punycode, non-ASCII, invalid UTF-8, NUL, empty name, trailing
  dot, extension ordering/absence/duplication, list/extension length errors,
  truncation and duplicate host_name entries.
- Executed tests: `Test53RawNamesAndStructuralErrors`, all variants through
  manager/SQLite, TLS endpoint control and malformed-input assertions.
- Result: arbitrary bytes are preserved; NUL and non-ASCII wire hostnames are
  not made valid by displaying or normalizing them. Duplicate/invalid boundaries
  are rejected independently of whether partial metadata can be shown.
- Limits: successful display does not establish certificate validity; the only
  disposable certificate is for example.test. SNI normalization is a named local
  interpretation, not a claim about every server's IDNA policy.

### 54 — HTTP Host-Header-Aware Segmentation

- Source: `internal/experiment/method54.go`.
- Implementation: HTTP-aware split locations; sequence-based reconstruction;
  complete-stream versus packet-local HTTP observations; controlled backend logs
  Method/RequestTarget/Host and validates the expected application response.
- Shared engines: TCP tracker, HTTP strict/reference engines and loopback
  net/http endpoint.
- Configuration: Variant 0–9, SegmentSize, custom HTTP bytes/Base64, named
  HTTP-STREAM profiles, confirmed local-endpoint mode.
- Subtests: contiguous Host, split field name, ordering, repeated data, gap,
  conflicting/mixed synthetic bytes, alternate hostname split and incomplete
  HTTP termination.
- Executed tests: `Test54HostBoundaryReconstructionAndEndpoint`, real backend
  Host confirmation with small socket writes, all variants through SQLite.
- Result: complete unambiguous streams reconstruct the complete Host. A partial
  packet parser is identified as an intentionally incomplete observer. Gaps and
  malformed/incomplete HTTP remain incomplete.
- Limits: socket write chunks do not guarantee wire TCP segmentation or replay
  arrival order. Ambiguous/gapped streams are not forwarded as complete requests.

## 4. Method 55

Reserved, with no assigned implementation. Catalogue validation rejects ID 55;
execution and lookup tests confirm rejection. It does not affect the active
method count. The registry UI explains the reserved position.

## 5. Existing-method updates

- 06: explicit mixed synthetic decoy/control overlap variant, retaining named
  first/last policies and the simulation evidence boundary.
- 35: passive response classifications plus an explicit, unapplied selective
  suppression model. Consistent normal teardown remains preserved; unknown
  origin stays inconclusive. No host firewall rule is installed.
- 38: separate record version, handshake legacy version, Supported Versions and
  unusual-version specimens. Version observations remain separate from 52.
- 46: existing multi-frame, multi-packet, reverse arrival, missing range,
  duplicate/conflict and ClientHello/SNI reconstruction paths retained and tested.
  Frame boundaries, packet headers and reconstructed handshake remain separate.
- 24: decoy header, OPTIONS, whitespace, unusual version and incomplete
  termination cases added without changing existing variants.
- 28: existing whitespace, OPTIONS, request-line, decoy, version and malformed
  termination variants retained and regression tested.

## 6. Composite scenario

`AnalyzeTCPIPComposite` invokes Methods 03, 06 and 35, retaining each Config,
comparison and scenario observation. It separately analyzes the combined trace.
`GET /api/v1/research/scenarios/tcp-ip-composite` exposes this deterministic
offline result through the authenticated API. It has no new method ID.

The combined report retains the strict emulator and TCP response observations.
Overall outcome remains OFFLINE_OBSERVATIONS_ONLY with endpoint NOT_MEASURED;
no component's favorable parser result can establish composite delivery.
Linux active filtering and actual combined endpoint replay are remaining work.

## 7. Registry, frontend and SQLite

`registry.json` and `advanced_registry.json` are validated as one 54-entry
catalogue. IDs 01–23 retain their original builder/strategy paths; 24–54 use
30 advanced builders plus the independent Method 42 migration path. Exactly
54 meaningful numbered files are checked by AST and registration tests.

The frontend loads server metadata, displays all 54 active entries, provides
variants/profiles and an IPv4/IPv6 selector for 48/50, and explains reserved 55.
Execution modes expose offline work independently from local HTTP/TLS tests.
The same API seeds dependencies/evidence and preserves results, artifacts and
per-trial endpoints in the existing SQLite record schema; no migration is needed.

## 8. Verification

Commands use workspace-local GOCACHE/GOMODCACHE. Executed checks include:

| Command | Outcome |
|---|---|
| `go test ./internal/experiment ./internal/packet ./internal/protocol/networkengine` | Passed after behavioral repairs |
| `go test ./...` | Passed, including server API, SQLite, original methods and laboratory helper tests |
| `go vet ./...` | Passed |
| `go test ./internal/protocol/networkengine -run '^$' -fuzz FuzzIPBoundaries -fuzztime=5s -parallel=2` | Passed; 237,861 executions in the initial run |
| `npm.cmd run lint` (frontend) | Passed |
| `npm.cmd run test` (frontend) | Passed: 3 files / 10 tests |
| `npm.cmd run build` (frontend) | Passed; embedded frontend rebuilt |
| `go build -trimpath -o bin/medodpi.exe ./cmd/medodpi` | Passed |
| `GOOS=linux GOARCH=amd64 go build -trimpath -o bin/linux-amd64/medodpi ./cmd/medodpi` (PowerShell environment equivalent) | Passed; runtime not exercised |
| `npm.cmd run test:browser` (frontend) | Passed: all 5 browser tests, including Methods 47–54 (23.9 seconds); selector accessibility and stale expected punctuation repaired |

Each new method's entire variant matrix executes through the real manager, then
checks SQLite result identity, preserved input hash, artifacts, invalid config,
and method-specific observations. Added tests assert expected reconstructed bytes,
gaps, conflicts, checksum status, extension ordering, invalid framing and actual
HTTP/TLS endpoint observations. No unexecuted Linux kernel tests are marked passed.

## 9. Evidence

Research metadata is stored independently of implementation/test status:

- TLS paper: Niere, Lange, Merget and Somorovsky, *Transport Layer Obscurity*,
  IEEE Symposium on Security and Privacy, May 2025, DOI
  `10.1109/SP61157.2025.00151`. Checked against the author university publication
  record, IEEE accepted-paper list and supplied open-access paper on 2026-12-05.
  Source measurement dates were not extracted; publication dates are not reused
  as measurement dates. Paper-specific historical results are not reproduced
  country/ISP measurements by MedoDPI.
- IPv6 draft: `draft-zedongjia-v6ops-ipv6eh-measurement-01`. Text dated
  2026-06-01, Datatracker last updated 2026-07-21. Checked 2026-12-05 at
  `https://datatracker.ietf.org/doc/draft-zedongjia-v6ops-ipv6eh-measurement/`.
  Datatracker labels it Active Internet-Draft (individual), while the displayed
  revision states expiry **2026-12-03**. Both facts are preserved. It has no
  approved IETF-standard status; its measurements do not establish a universal
  firewall bypass.
- User expansion specification defines local experimental requirements; it is
  not evidence of field effectiveness. Local regression date is 2026-12-05.

## 10. Remaining work and limits

- Methods 47–50 have offline analysis, not raw malformed-packet endpoint delivery.
  IPv4/IPv6 kernel reassembly behavior and UDP application acceptance still need
  an isolated, verified Linux harness. Their unavailable endpoint states are explicit.
- Method 35 has an unapplied suppression model, not active selective filtering
  or an endpoint-confirmed authenticity classifier. Composite endpoint replay
  is unmeasured. Normal live capture stays passive.
- Network profiles share bounded parsers and expose policy hypotheses; independent
  external parser/middlebox measurements remain future work.
- IPv6 jumbograms, ESP/AH decoding, VLAN PCAPs in the network differential and
  arbitrary encrypted protocol decryption are unsupported. Input, fragment groups,
  extension count, datagram range, TCP retention and packet-count limits apply.
- TLS sequence diagnostics are not a complete protocol state machine. Actual
  Go crypto/tls handshake and application outcomes are measured separately.
- Windows tests cannot validate Linux namespaces/NFQUEUE/AF_PACKET. No current
  field censorship resistance or ISP-specific success is claimed.
- This directory has no Git metadata, so Git diff/branch verification is unavailable.
