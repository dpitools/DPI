# Expansion audit — 2026-12-05

The workspace is not a Git checkout (`git status` and `git branch` both report
no repository). Existing work and capture/history files are preserved.
Go reports go1.27.4 windows/amd64.

All 46 numbered implementations already exist, including method12.go and
methods24–46. Their registrations and execution paths use the shared manager,
artifact storage, validation, SQLite records and dynamic frontend catalogue.
No structural migration of the original methods is necessary.

Existing engines: gopacket network decoding; bounded first/last TCP flow
reconstruction; HTTP strict/reference parsers; TLS record and cross-record
handshake analysis; DNS; authenticated QUICv1 Initial/CRYPTO reassembly;
passive response classification; emulator and scenario observation.
Disposable HTTP, TLS, DNS, h2c and QUIC migration endpoints already exist.

Gaps: no grouped IP fragment reconstruction, detailed extension-chain report,
UDP declared/captured boundary comparison, or independently registered methods
47–54. TLS SNI metadata lacks raw bytes and name entries. Catalogue bounds and
QUIC validation use 46-era assumptions. Frontend uses server metadata but its
introductory text is stale. Existing SQLite generic JSON records need no schema
change. Existing method 46 and HTTP method 28 already cover much of the requested
subtest matrix; preserve and regression-test those cases.

Implementation will add bounded shared network analysis, reuse the TCP/TLS/HTTP
engines, and retain raw specimens and parser policy names. Endpoint measurements
remain distinct from synthetic packet timing/order and offline acceptance.
Windows cannot validate Linux namespace/NFQUEUE interception. No unrestricted
active packet path is introduced.
