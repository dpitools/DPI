# Baseline before repair

Recorded December 5, 2026 (Asia/Tehran), before production source changes.

- Workspace has no `.git` directory; `git status --short` exits 128. Branch,
  staging state and history are unavailable. No commit or push was performed.
- Source/docs snapshot: `milestones/pre-qa-repair-20261205-013833.zip`.
- Existing databases, PCAPs, experiment directories, profiles and fixtures remain
  in place. Tests use temporary/dedicated data directories.
- Windows amd64, PowerShell, Go 1.27.4, Node 26.13.1, CGO_ENABLED=0.
- Module: `medodpi`; React 19, TypeScript, Vite; SQLite via modernc.
- Exactly 57 numbered method files already exist. Methods 55–57 are defined in
  `ADD METHOD 55 56 57.txt` and the current advanced registry. Historical reports
  and the current registry notice still describe 55 as reserved.

| Command | Initial result | Classification |
| --- | --- | --- |
| `go test ./...` | exit 1: default build cache access denied | ENVIRONMENTAL |
| `go vet ./...` | exit 1: default build cache access denied | ENVIRONMENTAL |
| `go build ./...` | exit 1: default build cache access denied | ENVIRONMENTAL |
| `go test ./...` with workspace GOCACHE only | exit 1: default module cache access denied | ENVIRONMENTAL |
| `go test -json ./...` with both workspace caches | exit 0: 529 passing test entries, including subtests; zero failures | PASS |
| `go vet ./...` with both workspace caches | exit 0 | PASS |
| `go build ./...` with both workspace caches | exit 0 | PASS |
| `npm run lint/test/build` via npm.ps1 | execution policy rejects npm.ps1 | ENVIRONMENTAL |
| `npm.cmd run lint` | exit 0 | PASS |
| `npm.cmd run test` | exit 0: 10 tests, 3 files | PASS |
| `npm.cmd run build` | exit 0 | PASS |
| `wsl --list --quiet` | exit 1: Wsl/E_ACCESSDENIED | ENVIRONMENTAL |

Go commands use process-local environment variables, without changing system
configuration: GOCACHE=`.gocache-debug`, GOMODCACHE=`.gomodcache-debug`.
Build/vet output is preserved in the matching baseline text files. The frontend
build regenerated the same initial asset names. Race tests require a C compiler;
no gcc was found in PATH at baseline. Ubuntu runtime and privileged lab testing
are not established by a Windows test or Linux cross-compilation.

The original browser assertions were also exercised before being corrected:
three workflows passed and two failed because they expected 54 catalogue rows
while the actual catalogue returned 57. This is PRE_EXISTING stale coverage,
not evidence of a newly introduced catalogue change. The initial browser report
is preserved as `browser-initial-20261205.json`.
