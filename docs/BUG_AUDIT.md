# Application bug audit

Audit date: 2026-12-04. Platform: Windows workspace. The checkout has no `.git` directory, so the Git baseline and a Git recovery point were unavailable. Existing milestone and test evidence was retained.

## Architecture observed

The application is a Go 1.26 backend (`cmd/medodpi`, `internal/server`) that embeds the React 19/TypeScript frontend built with Vite 7. Capture, packet decoding, flow tracking, protocol analysis, experiments, VPN observations and SQLite storage live under `internal/`. The browser calls authenticated REST endpoints and consumes packet updates; optional dumpcap/Npcap and TShark support capture and extended analysis. The app defaults to a loopback HTTP listener.

## Baseline and current validation

- Frontend production build passed; Vitest passed 10 tests.
- The first full Go run exposed three failures: incorrect method handling for `GET /api/v1/parsers/compare`, and orphaned artifacts after failed storage for experiment methods 3 and 24.
- Targeted server and experiment tests passed after repair. The full `go test ./...` and `go vet ./...` then passed.
- Rebuilt `bin/medodpi.exe`; the browser suite against that executable passed all 3 Playwright scenarios, including dedicated loopback capture and regression/research workflows.
- See [TEST_RESULTS.md](testing/TEST_RESULTS.md) for commands and evidence.

## Confirmed defects repaired in this pass

| Component | Defect and cause | Repair | Regression evidence |
|---|---|---|---|
| Parser API | `GET /parsers/compare` matched the `GET /parsers/{id}` profile route and returned a misleading 404. | Added an explicit GET route returning 405 with `Allow: POST`. | `TestAPIInvalidInputsAndMethodDispatch` and full Go suite pass. |
| Experiment storage | Fixture artifacts were written before SQLite persistence; a database error left unreferenced files on disk. | Remove the incomplete artifact directory on any error; retain it only after persistence succeeds. Applied to original and advanced experiment paths. | `TestAPIFailedExperimentStorageDoesNotOrphanArtifacts` passes for methods 3 and 24; full Go suite passes. |

## Scope limits

This pass validates the automated Windows suite and the browser's dedicated loopback workflow. It does not establish exhaustive correctness for every protocol, all 23 original method descriptors, Linux namespace/NFQUEUE runtime, real VPN lifecycle and simultaneous inner/outer capture, sustained load, or ISP behavior. The existing [feature status](feature-status.md), [platform notes](platforms.md), and [VPN report](vpn.md) describe those product limitations. Passing tests do not establish DPI bypass effectiveness.

The earlier [lowercase audit](bug-audit.md) also records 18 code-review defect groups. Some have focused regression tests in the current suite, but this pass did not reproduce or independently close every listed group. They must not be read as all resolved based only on the passing aggregate suite. This report closes the regressions that actually failed during this pass and records the broader remaining audit scope honestly.
