# Experiment engine audit

Registry, full manager paths, validation, compatibility, original/advanced
builders, method-specific observation closures, artifacts and assessment were
inspected. The two JSON layers resolve through one logical catalogue; all 57
stable IDs and real handlers are tested. No identities or registry data changed.

The manager intentionally permits one running experiment at a time, guarded by
its mutex. It does not advertise concurrent experiment execution. Cancel and
Close cancel the owned context; Close waits for release. Tests cover invalid
configuration, unavailable execution modes, history selection, result/artifact
identity, storage rollback and local endpoint cleanup.

MEDO-BUG-0008 repaired cancellation while acquiring/using storage. All three
execution branches now use one persistence helper. A successful transaction is
the completion boundary; a context-aborted uncommitted result becomes CANCELLED
in outcome, classification and assessment. Already observed trial/endpoint data
is preserved as partial evidence, never erased or reclassified as field success.
A bounded independent transaction saves that cancellation; save failures propagate.

Actual tests reserve SQLite's sole connection, run through a trial, cancel and
restore the connection. Simulator 03, protocol 24 and real local migration 42
all return and restore consistent CANCELLED records. This regression was repeated
20 times per branch. Existing pre-cancelled original/advanced/42 behavior and
storage-failure artifact cleanup tests also pass.

All registered 47–57 variants execute and persist hashes/results. Methods 55–57
remain offline only; absent OS adapters are rejected. Current field efficacy,
active server transformations and privileged lab orchestration are NOT_TESTED.
Race testing is BLOCKED by the absent CGO/C compiler environment.
