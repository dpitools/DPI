# Module audit

| Module | Inspection focus | Executed tests | Unverified scope |
| --- | --- | --- | --- |
| cmd/server/embedded | Startup, loopback, assets, shutdown | Go build, server integration, browser and historical startup PASS | Ubuntu runtime; every startup failure environment |
| storage | Full transaction/read/migration implementations; all callers | Unit/transaction/history copy/cancellation PASS | Exhaustive disk-full/power-loss schedules |
| capture | Interface selection, subprocess lifecycle, complete archive records, staged import, export, loss fields | Capture/server/browser loopback PASS | Every interface/driver; sustained load/drop accuracy |
| packet/tcp/flow | Full decode, checksums/options/TLS, sequence arithmetic, tracker/generation/snapshot/stream | Unit/integration, wrap/FIN-gap/malformed regressions PASS | Every packet/offload/overlap pattern; race detector |
| networkengine | Full IP/IPv6/UDP/fragment engine and method fixtures | Unit, method variants, IP fuzz PASS | Real endpoint fragmented-datagram delivery; jumbograms/AH/ESP unsupported |
| httpengine | Full HTTP/1, HTTP/2, fixtures and tests | Unit, h2 lifecycle, local endpoint, browser, HTTP fuzz PASS | Complete negotiated h2/flow-control semantics |
| dnsengine | Full bounded message/name/RDATA/reference paths | Unit, pointer corpus, resolver integration, DNS fuzz PASS | Every RR type and current public resolver behavior |
| quicengine | Header/authentication/frame/CRYPTO analysis, fixtures, migration adapter | RFC vector, overlap/gap tests, local migration, browser, fuzz PASS | Arbitrary protected traffic, live path effectiveness |
| tcpanalysis/recognizer | Shared reports and recognition method dispatch | Exercised through experiment/API suites | No standalone tests in these two packages; no real DPI equivalence |
| experiment | Registry/validation/manager/artifacts/comparison, numbered files and fixture consumers | All 57 manager paths; original behavior; all 47–57 registered variants; endpoint and cancellation coverage PASS | Full live historical reproductions, every original parameter combination |
| vpn/platform/laboratory | Provider validation, managed ownership, process/route evidence, protected storage, namespace ownership | Automated provider/storage/lifecycle/ownership tests and discovery PASS | Actual VPN connection/routing changes; privileged Ubuntu laboratory |
| frontend | Session/API, async state, method/profile filters and all browser test flows | 11 unit tests, tsc, build, 6 browser workflows PASS | All possible UI interactions and browser engines |

Inspection is not line-by-line formal verification of every subsystem. Confirmed
defects were changed only after reading their implementation and consumers.
Existing generated research/source archives and historical artifacts remain.
