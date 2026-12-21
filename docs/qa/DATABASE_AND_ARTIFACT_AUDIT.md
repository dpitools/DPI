# Database and artifact audit

Inspected storage initialization, migrations, PutBatch/Get/List/Delete/settings,
VPN mirrors, manager artifact write/cleanup and API artifact lookup. No schema,
migration version or existing database was changed to make tests pass.

Storage remains one SQLite connection in WAL mode with busy timeout and additive
research views/migration v2. Existing metadata callers retain PutBatch behavior.
The new PutBatchContext uses context-aware transaction/statement APIs so an
experiment cannot commit its pre-cancellation classification after waiting for
storage. Mirrored records remain in the same transaction.

| Verification | Result |
| --- | --- |
| Mirror insert/delete rollback and direct lookup | PASS |
| Additive migration / idempotent reopen / legacy experiment views | PASS |
| Cancelled batch contains no partial rows; subsequent write works | PASS |
| Experiment result/comparison atomicity and failed-storage artifact cleanup | PASS |
| All 57 manager identities; variant artifact hashes and stored input bytes | PASS |
| Protected synthetic key-log/profile import/removal | Existing API tests PASS; no actual user credentials used |
| Historical copy startup | PASS: 17 experiment and 4 capture records unchanged, integrity_check=ok |

Historical verification command:

```text
python scripts/verify-history-copy.py testdata/e2e-1796420355383/medodpi.db
```

The source was opened read-only and copied through SQLite's online backup API,
including its consistent committed WAL state. The rebuilt server started only
on the unique copy under .cache/qa-history-copy-*. Before/after row counts and
digests are in history-copy-20261205.json. Source packet files were not relocated,
so that check verifies database preservation/startup, not the copied library's
artifact availability. Independently, manager/API tests verify newly generated
artifact bytes, hashes, association and failure cleanup.

Power loss, full-disk durability and every historical schema/version were not
exhaustively tested. Initial snapshots and all old captures/history remain.
