# Implementation status after research integration

| Area | Actual state |
|---|---|
| Stable catalogue1-42 and five separate negative checks | Metadata extension implemented; original23 identities preserved. |
| Shared HTTP/DNS parser-differential infrastructure | Implemented with bounded parsers, named profiles, exact field differences and tests. |
| Shared TLS record/handshake/ClientHello extension | Implemented; framing cases and actual disposable Go TLS endpoint checks passed. |
| Shared QUICv1 Initial/frame/CRYPTO analysis | Implemented; authenticated vectors and independent TShark check passed. Version/transport limits remain explicit. |
| TCP35/36 and recognition41 | Offline/passive shared-engine observations and named models implemented; no active filtering or automatic production prefixing. |
| Advanced24-41 manager cases | Individual offline result/artifact/hash/storage tests passed. |
| Local endpoint support | HTTP24-30 and TLS37-40 targeted adapter tests passed; DNS29 artifact refinement needs its final candidate-specific rerun. |
| QUIC42 real migration | Missing active transport/peer validation; passive path observation does not substitute. |
| Additive API/SQLite/browser integration | Being completed by main integration agent; full final suite pending. |
| Native Linux full experiment harness | Not implemented/validated in Windows environment. |
| Actual provider tunnel lifecycle and field evidence | Not measured by this audit; no effectiveness claim. |

See `../experiments/METHOD_IMPLEMENTATION_MATRIX.md` and `METHOD_TEST_RESULTS.md` for per-ID capabilities. The requirement for all42 catalogue entries is implemented independently of the requirement for all42 fully validated live methods, which is not met.
