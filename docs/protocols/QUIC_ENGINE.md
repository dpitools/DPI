# Shared QUIC engine

`internal/protocol/quicengine` provides bounded QUICv1 Initial analysis to the existing Go service. It opens no sockets and changes no host network settings. QUIC has its own frame, CRYPTO stream and connection-ID state; TCP sequence tracking is not reused as a substitute for QUIC state.

## Implemented and exercised

- QUIC variable-length integers, long-header versions and CIDs, Initial token/packet lengths, coalesced packets, version-negotiation shape and short-header classification with explicit CID-length context.
- QUICv1 client and server Initial HKDF-SHA256/AES128-GCM keys, AES header-protection removal, packet-number reconstruction, authenticated plaintext and corrupted-tag rejection. Server Initial analysis requires the client's original destination CID. A caller can supply expected packet-number context.
- Bounded ACK/ACK_ECN ranges, CRYPTO, STREAM, flow-control, connection-ID, PATH_CHALLENGE/PATH_RESPONSE, close and selected extension-frame parsing. Unknown frame types stop parsing. Frames forbidden at Initial encryption level are reported as errors. Frame offsets refer to decrypted plaintext and include a packet index, not invented ciphertext offsets.
- Sparse CRYPTO ranges up to 1 MiB, explicit missing ranges, duplicate/conflicting byte counts and first/last-arrival reconstruction. Missing bytes are never supplied to the TLS parser as observed bytes. The strict profile rejects conflicts; experimental policies record their limitations.
- Every complete reconstructed handshake is enumerated. ClientHello metadata uses the single shared `packet.ParseClientHello`, including SNI, ALPN and extension boundaries. Hostnames retain raw text and strict UTS46/IDNA ASCII/Unicode normalization through `golang.org/x/net/idna`; invalid Punycode-like strings remain invalid.
- Cases31-34 build independent authenticated, offline Initial artifacts. Their TLS1.3-shaped ClientHello includes an X25519 public key, h3 ALPN and QUIC transport parameters. Keys and randomness are deterministic fixtures. Construction, parsing and Initial authentication do not prove endpoint interoperability or a completed TLS/h3 connection.
- A bounded, synchronized CID/path observer records connection sightings and candidate address changes. Passive changes remain UNVALIDATED. RTT is unknown unless explicitly supplied by a cooperating transport observation. Snapshots own their mutable slices.

## Public API

`Analyze(input,profile) Result` handles a standalone client Initial. `AnalyzeWithOptions` accepts original DCID, direction, expected packet number and known short-header CID length. `Case(method,variant)` returns original UDP payload bytes for methods31-34, `BuildInitial` protects caller-supplied plaintext, and `QUICClientHello` builds the common synthetic QUIC/TLS input. `NewTracker().Observe(PathObservation)` records passive path evidence.

`TransportAdapter` is the integration boundary for a genuine migration-capable endpoint implementation. `RunMigration` requires explicit loopback endpoints, a bounded timeout, an expected application SHA256, completed endpoint handshake, validated new path, continuous connection and matching before/after application hashes. No suitable transport implementation is installed in this repository; `MigrationCapability()` reports BLOCKED. Method42 active migration is therefore not presented as implemented or tested. Changing a source address in a fixture is not migration validation.

## Evidence from executed tests

`go test -count=1 ./internal/protocol/quicengine` passed. Tests include independent RFC9001 Appendix A.1 keys, Appendix A.2 AES header mask, the published 1200-byte encrypted client Initial and its reconstructed `example.com` ClientHello; synthetic Initial roundtrips; altered tags; wrong direction; missing original DCID; malformed lengths and ACK ranges; all31-34 cases; overlapping/sparse CRYPTO data; IDNA errors; coalescing; forbidden STREAM-at-Initial detection; and unvalidated passive path changes. An optional installed TShark test independently decrypts a generated method31 UDP/443 PCAP and reports version `0x00000001`, protected packet number `2` and SNI `example.test`; it passed in 0.13 seconds. The independent RFC packet is in `internal/protocol/quicengine/testdata` with provenance.

`go test ./internal/protocol/quicengine -run=^$ -fuzz=FuzzQUICDatagram -fuzztime=3s -parallel=2` passed on Windows: six seeds, 11 executions, no failure. This short run is regression evidence, not proof against every malformed input.

## Limits

Only v1 Initial decryption is supported. v2 visible-header type mapping is recognized but v2 decryption is not attempted. Handshake, 0-RTT and application payloads remain encrypted without negotiated session keys. Retry integrity, live packet-number-space orchestration, HTTP/3/QPACK, endpoint transport migration and successful application delivery are not established. The engine is intentionally bounded to 65535 input bytes, 32 coalesced packets, 4096 frames/datagram, 256 ACK ranges/frame, 1 MiB CRYPTO extent, 256 observed connections, 16 trusted CID aliases/connection and 256 path events/connection.

Standards: RFC9000 sections12,17-19 and Appendix A; RFC9001 sections5,7 and Appendix A; RFC5890-5895 and Unicode UTS46. These protocol standards do not establish effectiveness against a real censor.
