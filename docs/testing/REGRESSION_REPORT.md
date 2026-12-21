# Regression scope and remaining QA

The original analyzer bug audit is retained in `../bug-audit.md`. Repairs in progress include protected profile validation, transactional metadata, capture/session preservation and cancellation, shared TCP state/reassembly, boolean filters, logical emulator hashes, session-qualified SSE, shutdown, strict API inputs, key-log concurrency and browser channel/stale-resource handling.

New modules must not undo those repairs. The final regression suite must rebuild the embedded frontend and Go binaries, then exercise actual API/browser behavior against that rebuilt executable. Passing only parser units does not validate capture, UI or shutdown; passing only the browser baseline does not validate all42 methods.

Compatibility tests must preserve original23 numbering, old result access and SQLite data. New modes remain additive. Method42 active execution stays unavailable until a genuine transport/path-validation dependency exists. No current field-success statement is permitted based on these local regressions.

Targeted integration results so far are in `TEST_RESULTS.md`; the complete debugging report is finalized by the main QA pass after integration.
