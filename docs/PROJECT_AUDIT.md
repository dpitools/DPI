# Existing project audit

Expansion baseline: 2026-12-04. This is the existing repository, not a new application. No `.git` repository exists at this location; recovery uses `milestones/pre-bugfix-audit-20261204.zip`. Uncommitted work includes the ongoing bug repairs and must be retained.

| Component | Actual source | Condition before third-spec integration |
|---|---|---|
| Browser service entry | `cmd/medodpi/main.go`, `embedded/embed.go` | Existing localhost Go service with embedded Vite frontend. |
| REST/SSE and local session protection | `internal/server/*.go` | Implemented; ongoing audit repairs lifecycle, cursor, selection and validation defects. |
| Passive capture/import/export | `internal/capture/*.go` | Implemented, streamed full archives with bounded retained queries; Windows Npcap loopback previously exercised. |
| Packet decode | `internal/packet/*.go` | Shared gopacket decoder, TLS parsing and raw-byte details; protocol coverage partial. |
| TCP serial arithmetic/tracker/reassembly | `internal/tcp/`, `internal/flow/` | Shared implementation with bounded streams and inference labels; not full endpoint TCP state. |
| Original research | `internal/experiment/registry.json`, `method01.go`?`method23.go`, `manager.go` | 23 descriptors, 22 offline builders, separate adaptive method 12, simplified simulated trials. Live methods incomplete. |
| Negative claims | `internal/experiment/negative*.go` | Five independent structural/conformance checks; not five additional proven evasion methods. |
| VPN integration | `internal/vpn/` | Installed-client adapters, protected profile files, process/interface/route observations and managed process controls. Actual per-provider tunnel lifecycle remains unvalidated here. |
| Persistence | `internal/storage/sqlite.go` | modernc SQLite; generic records/settings and VPN mirror tables. Metadata transaction repairs already in progress. |
| Controlled agents/lab | `cmd/client-agent/`, `cmd/server-agent/`, `internal/laboratory/`, `lab/` | Source and cross-builds exist. Linux runtime/NFQUEUE orchestration incomplete; Windows cannot validate native namespaces. |
| Browser UI | `frontend/src/` | React/TypeScript with virtual packet rows, detail/hex, flows, research, VPN and settings. Existing channel/stale-resource defects being repaired. |
| HTTP/DNS differential and native QUIC Initial | New shared protocol packages being introduced | Missing at expansion baseline; new code needs its own conformance, malformed-input and integration evidence. |
| Real QUIC migration transport | No real migration-capable adapter at baseline | Missing dependency. Observing address/CID changes cannot prove endpoint path validation. |

Versions from repository: Go module declares 1.26.0; gopacket 1.1.19; modernc SQLite 1.44.3. Frontend manifests use React 19.2, Vite 7.2, TypeScript 5.9, Vitest 4 and Playwright 1.65 ranges. The lockfile controls installed frontend versions. No major dependency upgrade is needed for catalogue metadata.

Parent agent reran existing Go tests, frontend type checks/tests and the existing actual Chrome/Npcap browser scenario successfully before this expansion. Those baseline results do not validate new modules. The final suite must run again after integration. The shipped executable and embedded bundle must be rebuilt from the final source.

Confirmed defects and ongoing fixes are recorded in `bug-audit.md`; pre-existing incomplete features are in `feature-status.md`. This audit does not turn those gaps into completed capabilities.

## Integration checkpoint

Shared HTTP/DNS/differential, authenticated QUICv1, enhanced TLS and advanced24-41 manager cases have now been added. Targeted offline and selected disposable endpoint tests passed as reported in `testing/TEST_RESULTS.md`. Additive API/schema/browser work and the full final regression suite are still being finalized. This does not change the recorded pre-expansion baseline or validate field/Linux/provider behavior.
