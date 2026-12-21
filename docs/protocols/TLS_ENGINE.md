# Shared TLS engine

The shared implementation remains in `internal/packet/tls_analysis.go`, `tls_builder.go`, `tls.go` and `tls_stream.go`. Original method7, new methods37-40, flow TLS analysis and the QUIC engine consume the same ClientHello semantics.

`AnalyzeTLS` records TLS record headers, versions, content types, lengths, logical handshake boundaries and record associations. `ParseClientHello` validates lengths and extracts visible SNI, ALPN, supported versions, cipher suites and extensions/padding. Original packet bytes remain in the capture; logical stream fields never invent packet offsets.

Three boundaries are independent: TCP segment ranges, TLS record boundaries and handshake/extension ranges. A user-space Write call is not a measured TCP segment. Small records and a split record header are different experiments. Record legacy version fields are not negotiated TLS versions. ECH can hide the intended hostname; encrypted application content stays encrypted without compatible supplied secrets.

New offline cases37-40 compare reconstructed-stream interpretation with an explicitly incomplete record-local hypothesis. This is a declared model difference, not a standards-compliant endpoint replica. Actual disposable Go crypto/tls baseline/candidate tests separately report handshake completion, implementation/runtime version, response hashes and application result. The actual size-inflation endpoint uses enlarged ALPN offerings to grow a genuine generated ClientHello; offline padding structure is a separate artifact and must be described as such.

Main-agent targeted tests `TestDisposableLocalEndpointObservationsAreRealAndSeparate/method37` through `/method40` passed during integration. They use ephemeral certificates, loopback listeners and fixed request/response markers; no public TLS server or production connection is touched. These results validate that Go implementation/configuration only. No present-day Iranian TLS-fragmentation effectiveness is established.

Bounds and malformed-input handling remain necessary at every record,24-bit handshake and extension length. Full post-integration parser/build/browser QA is recorded in the testing reports.
