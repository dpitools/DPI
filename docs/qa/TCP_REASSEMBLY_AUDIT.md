# TCP reassembly audit

Inspected shared flow tracker, sequence helpers, immutable segment/snapshot
ownership, capture API callers, emulator and experiment stream consumers.

The tracker keys bidirectional transport tuples and connection generations,
preserves arrival-indexed segments and uses serial-number arithmetic. Stream
reconstruction has explicit first/last policies, sequence bases, overlaps,
visible gaps and truncation limits. It does not authenticate endpoint state.

Confirmed repairs: MEDO-BUG-0006 and 0007. The first observed FIN's payload-end
sequence now bounds known missing tail ranges. Snapshot copies own that pointer.
No absent byte is inserted into the stream hex. Empty-prefix gaps are retained
by downstream consumers, and the shared observer also reports incomplete stream
evidence. Malformed packet/header/option evidence is not hidden by a valid prefix.

| Property | Test evidence | Status |
| --- | --- | --- |
| Handshake / bad SYNACK / scale direction | tracker/audit tests and actual SYN-data method tests | PASS |
| Sequence wrap / first-last overlap | tracker and tcp arithmetic suites | PASS |
| Leading gap and later fill | existing audit tests | PASS |
| Missing tail before FIN, no prefix, wrap, snapshots, later fill | fin_gap_regression_test.go | PASS |
| Consumer completeness under both policies / generic observer / three TCP research families | stream_gap_regression_test.go | PASS |
| Malformed packet after valid stream / empty capture | tcp_parse_regression_test.go | PASS |
| Flow reuse / retention / snapshots | tracker and capture tests | PASS |
| Real endpoint overlap acceptance and all race schedules | No sufficient environment/evidence | NOT_TESTED / BLOCKED |

Conflicting bytes retain policy-dependent interpretations and overlap evidence;
the endpoint interpretation remains unknown. A FIN may itself be untrusted or
inconsistent, and streams without a captured start/end cannot establish unseen
application bytes. No universal stack-reassembly equivalence is claimed.
