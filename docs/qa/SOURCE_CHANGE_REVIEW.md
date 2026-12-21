# Source change review

Compared against the pre-repair ZIP because Git metadata is absent. Dependency manifests and lockfiles match the snapshot byte for byte. No numbered method identity or registry JSON changed. Only numbered method42.go changed, to use shared cancellable persistence. Generated frontend assets and Windows/Linux binaries were rebuilt; previous runtime files are in milestones/pre-qa-runtime-20261205-014928.zip. SOURCE_CHANGES.patch contains the text diff; generated reports, caches, screenshots and test data are excluded.

| Change | File |
| --- | --- |
| MODIFIED | `README.md` |
| MODIFIED | `docs/method_engine/METHODS_47_55_IMPLEMENTATION_REPORT.md` |
| MODIFIED | `frontend/e2e/browser.spec.ts` |
| ADDED | `frontend/e2e/methods57.spec.ts` |
| MODIFIED | `frontend/e2e/research.spec.ts` |
| MODIFIED | `frontend/src/features/research/Research.tsx` |
| MODIFIED | `frontend/src/features/research/ResearchTools.test.tsx` |
| MODIFIED | `frontend/src/features/research/ResearchTools.tsx` |
| MODIFIED | `internal/experiment/advanced.go` |
| ADDED | `internal/experiment/cancellation_regression_test.go` |
| MODIFIED | `internal/experiment/expansion_shared.go` |
| MODIFIED | `internal/experiment/manager.go` |
| MODIFIED | `internal/experiment/method42.go` |
| ADDED | `internal/experiment/stream_gap_regression_test.go` |
| MODIFIED | `internal/experiment/tcp55_57_test.go` |
| ADDED | `internal/experiment/tcp_parse_regression_test.go` |
| MODIFIED | `internal/experiment/tcp_research.go` |
| ADDED | `internal/flow/fin_gap_regression_test.go` |
| MODIFIED | `internal/flow/tracker.go` |
| MODIFIED | `internal/packet/tls_analysis.go` |
| ADDED | `internal/packet/tls_regression_test.go` |
| MODIFIED | `internal/protocol/httpengine/h2.go` |
| ADDED | `internal/protocol/httpengine/h2_state_regression_test.go` |
| ADDED | `internal/server/parser_catalogue_regression_test.go` |
| MODIFIED | `internal/server/research.go` |
| ADDED | `internal/storage/context_regression_test.go` |
| MODIFIED | `internal/storage/sqlite.go` |
| ADDED | `scripts/qa-report.py` |
| ADDED | `scripts/verify-history-copy.py` |
