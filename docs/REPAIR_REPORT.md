# Repair report

Date: 2026-12-04. Two defect groups were reproduced by the existing Go test suite and repaired.

| Defect | Root cause | Repair | Verification |
|---|---|---|---|
| `GET /api/v1/parsers/compare` returned 404 instead of 405. | The parser profile wildcard treated `compare` as a profile ID. | Added an explicit GET handler that returns 405 and `Allow: POST`. | `go test ./internal/server ./internal/experiment`; then full `go test ./...`. |
| Failed experiment persistence orphaned generated files. | Experiment files were written before the SQLite record, with no rollback when the write failed. | Added deferred directory cleanup to original and advanced experiment execution; mark artifacts committed only after successful database persistence. | `TestAPIFailedExperimentStorageDoesNotOrphanArtifacts` passed for methods 3 and 24; full `go test ./...`. |

Changed source files: `internal/server/research.go`, `internal/experiment/manager.go`, and `internal/experiment/advanced.go`. No dependency versions changed.

The frontend build, frontend tests, Go vet, rebuilt Windows executable, and all 3 browser end-to-end scenarios also passed. Platform and product limits remain in `KNOWN_LIMITATIONS.md` and `feature-status.md`.
