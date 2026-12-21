# MedoDPI bug audit and regression plan

Baseline: 26 Go tests, TypeScript checks and three component tests pass. Passing baseline checks do not establish that the implementation is bug-free. A source milestone backup is saved in milestones/pre-bugfix-audit-20261204.zip.

Priority order: P0 security/control boundaries; P1 incorrect data, races, stuck operations or lost records; P2 misleading UI and recovery defects. Entries below are confirmed from code review and are being reproduced and repaired; they are not fixed merely by listing them.

| ID | Priority | Confirmed defect group |
|---|---|---|
| B01 | P0 | OpenVPN executable directives can be hidden inside unvalidated blocks or quoting; JSON public listeners can bypass case/type checks |
| B02 | P1 | Concurrent VPN connects are not reserved atomically; disconnect/exit can overwrite terminal states; stopping profiles can be removed |
| B03 | P1 | Capture setup failure can leave an active state forever; imports cannot be cancelled; shutdown can close SQLite during finalization |
| B04 | P1 | A malformed capture clears the previously loaded session before validation; failed uploaded files can become orphaned |
| B05 | P1 | Flow snapshots share mutable protocol/segment arrays; reassembly is performed while blocking capture reads |
| B06 | P1 | Gap-fill packets are misclassified as retransmissions; simultaneous open/repeated SYN and invalid SYNACK handling can corrupt inferred state |
| B07 | P1 | Leading stream gaps after an observed SYN are hidden; TLS metadata can therefore look complete when it is not |
| B08 | P1 | Native filter protocol/existence/inequality and mixed boolean semantics are incorrect in several cases |
| B09 | P1 | Emulator hashes arrival-order payloads instead of reconstructed streams; strategy selection compares raw trial counts and accepts invalid history |
| B10 | P1 | Oversized fixture payloads can overflow IPv4 lengths; explicit zero-value protocol settings are lost to defaults |
| B11 | P1 | SSE packet cursors are not session-qualified; write failures and process shutdown are not coordinated correctly |
| B12 | P1 | Metadata mirroring is not transactional; profile removal leaves a stale mirror; direct history lookup stops after 1,000 records |
| B13 | P1 | Concurrent TLS key-log replacement/removal can desynchronize memory, files and SQLite |
| B14 | P1 | Channel changes can fetch/control the wrong channel; stale resource responses/rows and page-local sorting can mislead users |
| B15 | P2 | Unknown counters are shown as measured zero; route lookup/driver detection can mislabel VPN evidence |
| B16 | P2 | Invalid API channels/backends/settings/trailing JSON are silently accepted; empty/old packet selections can be exported incompletely |
| B17 | P2 | Browser reconnection after a backend restart can stall; panel/selection state and several labels need correction |
| B18 | P1 | Lab rollback can leave host-side temporary links and cleanup can partly delete resources before discovering a busy namespace |

Known unimplemented product features remain tracked in feature-status.md. This audit fixes defects in the existing app; it does not label missing live NFQUEUE methods or untested Linux/VPN behavior as complete.
