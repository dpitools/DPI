# Change journal

All changes dated December 5, 2026. Initial source/docs and runtime snapshots
exist under milestones. Existing user data was not deleted or replaced. No
dependency upgrades, schema changes, commit or push were performed.

| Change | Defect / inspected impact | Correction / regression evidence | Result / remaining risk |
| --- | --- | --- | --- |
| QA-01 | No Git metadata; denied default caches and npm.ps1 | Source snapshot, process-local Go caches, npm.cmd; recorded baseline | Baseline 529 passing entries; no functional baseline failures. Git operations unavailable. |
| QA-02 | 0001–0002; full TLS parser/builders, TLS and QUIC callers/tests inspected | Empty-input/list regression tests failed first; minimal shared checks | Targeted + all protocol/experiment consumers PASS; no TLS session claim. |
| QA-03 | 0003–0005; UI matcher, inspector, registry layers, server profile inventory, browser consumers inspected | Failed unit/discovery/browser reproductions; family-safe matching, existing profile registration, 57-method notice/counts | Frontend type/unit/build and profile API tests PASS; later 6 browser workflows PASS. |
| QA-04 | 0006; full tracker, snapshots, capture API, emulator, stream/TCP research consumers inspected | Failed FIN-gap tests first; retain bounded observed FIN end, propagate empty gap streams | Both policies/wrap/gap-fill and dependent flow/capture/packet/experiment suites PASS. Passive acceptance remains inferred. |
| QA-05 | 0007; TCP PCAP report and all AnalyzeProtocol stream consumers inspected | Failed empty/truncated capture cases; propagate framing/option errors | Focused and dependent tests PASS; raw bytes/report preserved. |
| QA-06 | 0008; manager dispatch, original/advanced/42 lifecycle, storage transactions/mirrors, migration tests inspected | Real DB-connection blocking reproduction failed first; cancellable transaction + consistent cancelled persistence | Simulator/protocol/QUIC regression PASS, repeated 20 times each; storage/experiment/full tests PASS. Race proof blocked. |
| QA-07 | 0009; full HTTP/2 parser, fixtures, local h2 endpoint and HTTP consumers inspected | Four invalid sequences failed first; bounded directional lifecycle checks | Valid DATA/CONTINUATION controls, dependent suites and repeated HTTP fuzz PASS. Full negotiated h2 state not certified. |
| QA-08 | Original baseline freeze expected all files except 05/15/54 byte-identical | Necessary 42 persistence change caused a source-freeze failure; documented exact 42 exception with direct migration cancellation test | Explained NEWLY_INTRODUCED test failure resolved; identities and all other baseline file hashes still checked. |
| QA-09 | Historical database safety and runtime packaging | Read-only online backup; start rebuilt backend on isolated copy; compare metadata digests and integrity | 17 experiment + 4 capture rows unchanged; Windows executable/frontend and Linux binaries rebuilt. Ubuntu execution blocked. |

The temporary hostname probe did not establish a product bug; the pinned IDNA
profile already rejected empty/root hosts. Its unsupported trailing-dot
expectation was corrected by discarding that new probe, with no product change.
No original regression assertion was removed for that investigation.

Full source review is preserved in SOURCE_CHANGES.patch and
SOURCE_CHANGE_REVIEW.md. No unexplained functional regression remains in the
executed tests. This is evidence of tested behavior, not proof of universal
absence of bugs.
