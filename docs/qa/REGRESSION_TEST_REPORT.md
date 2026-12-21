# Regression test report

Final state: all executed functional tests pass. Overall verification remains
PARTIALLY VERIFIED because significant OS/lab/race criteria are unavailable.

Commands run at repository root with process-local GOCACHE=.gocache-debug and
GOMODCACHE=.gomodcache-debug. No system environment setting was changed.

| Command | Exit / actual outcome | Evidence |
| --- | --- | --- |
| `go test -json ./...` before source changes | 0; 529 pass, 0 fail, 0 skip test entries | baseline-go-test-20261205.jsonl |
| Focused new regressions before fixes | 1; reproduced exact defects | BUG_REGISTER.md and execution transcript |
| `go test ./internal/experiment/...` and affected shared package suites | 0 | Execution transcript, final equivalent package entries |
| `go test -json -count=1 ./...` after repairs | 0; 557 pass, 0 fail, 0 skip test entries | final-go-test-20261205.jsonl, run-summary-20261205.json |
| `go vet ./...` | 0 | final-go-vet-20261205.txt (empty successful output) |
| `go build ./...` | 0 | final-go-build-20261205.txt |
| `npm.cmd run lint` | 0 | TypeScript check |
| `npm.cmd run test` | 0; 11 tests across 3 files | Vitest execution |
| `npm.cmd run build` | 0 | Rebuilt embedded production assets |
| `node scripts/test-browser.mjs` | 0; 6 workflows | docs/browser-test-results.json and browser-test-context.json |
| `python scripts/verify-history-copy.py testdata/e2e-1796420355383/medodpi.db` | 0 | history-copy-20261205.json |
| `go test ./internal/experiment -run TestCancellationWhileWaitingForStorageCannotPersistSuccess -count=20` | 0; each of 3 branches repeated 20 times | Execution transcript |
| `go test -race ./internal/experiment/...`, `go test -race ./...` | 2; BLOCKED, CGO unavailable | CROSS_PLATFORM_TEST_REPORT.md |
| Linux amd64 build of app and both agents | 0; cross-compilation only | Rebuilt bin/linux-amd64 artifacts |

Counts include Go subtests and fuzz corpus seed entries; they are not 557
independent top-level test functions. Seven packages report no standalone test
files; their package-level `skip` entries are not failed or skipped test cases.
Consumers exercise protocol recognizer/tcpanalysis through experiment/API tests.

Fuzz commands used `go test PACKAGE -run '^$' -fuzz '^NAME$' -fuzztime=5s -parallel=2`:

| Package / fuzz name | Executions | Result |
| --- | --- | --- |
| internal/packet / FuzzTLSFraming | 87,258 | PASS |
| internal/protocol/networkengine / FuzzIPBoundaries | 165,931 | PASS |
| internal/protocol/dnsengine / FuzzDNSParsers | 79,509 | PASS |
| internal/protocol/httpengine / FuzzHTTPParsers (initial) | 145,013 | PASS |
| internal/protocol/quicengine / FuzzQUICDatagram | 131,986 | PASS |
| internal/packet / FuzzTCPOptionBoundaries | 72,919 | PASS |
| internal/protocol/httpengine / FuzzHTTPParsers (after h2 fix) | 62,135 | PASS |

The initial real browser run failed exactly two outdated 54-row assertions;
three other workflows passed. Expectations were corrected to the authoritative
57 entries, without weakening row-count assertions, and independent 55–57
browser execution was added. The source-freeze test's intentional Method 42
exception is documented in CHANGE_JOURNAL.md. No original test was deleted.

Final review: snapshot-based text diff, unchanged dependency/registry files,
method AST/mapping checks, exact 57 manager subtests, all 47–57 variants, API
artifact hashes, frontend/browser outcomes and historical-copy integrity.
No unexplained functional regression remains in executed checks.
