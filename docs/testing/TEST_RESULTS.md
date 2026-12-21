# Validation pass — 2026-12-04

Commands and results from the current repair pass:

| Command | Result |
|---|---|
| `npm.cmd test` (from `frontend`) | PASS: 3 test files, 10 tests. |
| `npm run build` (from `frontend`) | PASS: TypeScript check and Vite production build. |
| `go test ./...` (with workspace-local `GOMODCACHE` and `GOCACHE`) | Initial run exposed three regressions; after fixes, PASS across all packages. |
| `go test ./internal/server ./internal/experiment` | PASS after the repairs. |
| `go vet ./...` (workspace-local caches) | PASS. |
| `go build -o bin/medodpi.exe ./cmd/medodpi` | PASS; rebuilt Windows backend with embedded frontend. |
| `node scripts/test-browser.mjs` | PASS: 3 Playwright scenarios against the rebuilt executable. |

The first full Go run reported `GET /parsers/compare` as 404 instead of 405 and found orphaned artifact directories on injected storage failures for methods 3 and 24. Both defect groups were repaired, then the targeted and full suites passed. The browser run includes dedicated loopback capture. It did not exercise a user VPN or Linux lab. See [../BUG_AUDIT.md](../BUG_AUDIT.md) and [../REPAIR_REPORT.md](../REPAIR_REPORT.md).

---

# Expansion test evidence to date

During this session the main/owning agents executed targeted tests with these reported outcomes:

| Scope | Executed evidence | Result |
|---|---|---|
| Existing analyzer baseline | Existing Go tests, TypeScript/Vitest and original actual Chrome/Npcap scenario | Passed before expansion; final regression must rerun. |
| Advanced24-41 | Individual `TestEveryExpandedEntryHasIndependentOfflineResult` subtests | Passed: preserved result/artifacts/hashes/SQLite; no endpoint result fabricated. |
| HTTP24-26,28 | Disposable Go HTTP endpoint baseline/candidate observations | Passed within local implementation; candidate rejection stays distinct. |
| HTTP27 / DNS29-30 | Genuine disposable h2c and named x/net DNS UDP/TCP adapters | Targeted tests passed repeatedly; final DNS29 candidate-specific rerun required after artifact refinement. |
| TLS37-40 | Disposable Go crypto/tls handshake and expected application-response hashes | Passed within local Go implementation/configuration. |
| QUIC31-34 | RFC9001 key/header/protected-packet vectors, authentication/tag errors and optional TShark independent decode | Passed within shared offline QUIC engine. |
| QUIC42 | Passive CID/path observer and missing active transport refusal | Passive checks passed; actual migration BLOCKED. |
| Native Linux namespace/NFQUEUE | Not executed; Windows/WSL availability prevents runtime lab | BLOCKED, no claimed Linux runtime pass. |
| Real VPN/provider/field outcome | Not executed | Unvalidated; fake processes are only manager tests. |

HTTP27 and DNS29-30 endpoint adapters have passed targeted repeated tests. DNS29 artifact refinement still requires its final candidate-specific resolver run. Final full suite, rebuilt embedded bundle/executable, browser tests and artifact manifests must be recorded before overall QA is declared complete. See `../experiments/METHOD_TEST_RESULTS.md` for all42 individual scope rows and the main `../TEST_RESULTS.md`/`../FINAL_QA_REPORT.md` after final QA.
