# One experiment lifecycle

The existing `internal/experiment.Manager` remains the only run manager. Original1-23 retain explicitly labeled simulation and method12 adaptive selection. Advanced24-41 use the same manager with typed dependencies, baseline/candidate analysis and artifacts.42 refuses active/offline execution that would fabricate migration.

1. Load the stable method ID, validate configuration/mode/trial count/input limits and resolve selected-mode dependencies. A local endpoint run requires explicit confirmation. Live/lab execution refuses the absent verified interception harness.
2. Record platform, environment, observation mode, configuration and path-context observations. A running VPN process is not proof of the route used by the trial.
3. Generate or load original baseline and candidate bytes, retaining both. Analyze the same selected named parser profiles. Input normalization never replaces the preserved original.
4. Store complete parser results and exact field-path differences through `differential.Compare`. Parser/model divergence remains separate from endpoint and application results.
5. For a supported local endpoint mode, start a disposable loopback implementation, execute baseline/candidate, and retain actual acceptance/rejection, timing, hashes and application result. No arbitrary public endpoint is accepted by this adapter.
6. Retain every repetition. Offline deterministic repetitions are reproducibility checks, not independent field-success statistics. Endpoint repeats use real disposable requests/connections and identify their implementation.
7. On cancellation/timeout, stop work and report an explicit inconclusive/cancelled outcome rather than success. Shutdown waits finalization before closing SQLite.
8. Persist the result and parser comparison together through the existing transaction store. Save baseline/input bytes, generated fixture PCAPs when available, analysis JSON, SHA256, sizes and coverage labels on disk.

`INPUT_GENERATED`, `PARSER_DIFFERENCE_DETECTED`, `ENDPOINT_REJECTED`, `APPLICATION_REQUEST_SUCCEEDED`, `BASELINE_FAILED` and `INCONCLUSIVE` describe different observations. No local outcome is promoted to FIELD_MEASURED.

A real namespace test still needs four independent capture points, controlled endpoint logs and a verified response path. This lifecycle does not hide that missing orchestration behind a catalogue entry.
