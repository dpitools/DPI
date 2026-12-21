# Architecture audit

Date: December 5, 2026. Scope: inspected source and executed Windows tests.
Overall status: PARTIALLY VERIFIED; unavailable lab/OS adapters remain explicit.

| Component | Actual implementation | Ownership / verification |
| --- | --- | --- |
| Backend | cmd/medodpi/main.go, internal/server | Loopback Go HTTP server, shutdown context; API and startup/shutdown tests PASS |
| Frontend | frontend/src/main.tsx, App.tsx; React/TypeScript/Vite | Compiled assets embedded by embedded/assets.go; 11 unit tests, type check, production build, 6 browser tests PASS |
| Storage | internal/storage | modernc SQLite, one connection, WAL, transactional metadata/mirrors, additive migration v2; package tests and historical-copy startup PASS |
| Capture | internal/capture | dumpcap process, complete-record archive writer, staged import, bounded retained packets; import/export and controlled loopback capture PASS |
| TCP observation | internal/packet, internal/tcp, internal/flow | Shared decoder, serial arithmetic, bounded generation-aware tracker and first/last policies; unit/integration tests PASS |
| Protocols | internal/protocol/{httpengine,dnsengine,networkengine,quicengine,tcpanalysis,recognizer}; packet TLS engine | Shared offline parsers; tested scope PASS; not a full protocol-stack certification |
| Experiments | internal/experiment | Single-running-job manager, contexts, per-method setup/builders, evidence, artifacts and SQLite; all 57 manager paths PASS |
| Registry | registry.json + advanced_registry.json through LoadCatalogue | One validated logical catalogue, exactly 57 IDs, copied metadata; no registry identity changed |
| Local endpoints | local_endpoint.go, local_dns.go, local_h2.go, local_quic.go | Disposable loopback listeners with cleanup and independent response/handshake observations; package/browser tests PASS |
| VPN | internal/vpn and internal/server/vpn*.go | Six adapters, profile protection, managed process/session controls, route/interface evidence; automated tests/discovery PASS; real tunnel lifecycle NOT_TESTED |
| Laboratory | internal/laboratory, lab/*.sh, two agent commands | Namespaces and ownership-aware isolated helpers; mocked/syntax/ownership tests PASS on Windows; privileged Ubuntu runtime BLOCKED |

The application has no Node runtime server requirement. Node builds/tests the
frontend. Packet bytes live in captures and artifacts; SQLite stores references
and structured metadata. Endpoint evidence and simulator output remain separate.
No framework, dependency version, database schema, method ID, service bind
address, routing, DNS or VPN connection configuration was changed.

Long-lived ownership: Server owns cancellation and closes capture managers,
experiment manager and VPN manager before closing storage. Each capture manager
owns its dumpcap process and done channel. The experiment manager owns one run
context/done channel; Close cancels and waits. HTTP requests/SSE inherit request
and server cancellation, with bounded SSE writes. VPN exit observers are guarded
against writing after manager shutdown; existing confirmed VPN sessions are left
running by the existing Close policy. Race-detector proof remains BLOCKED.
