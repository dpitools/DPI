# Component audit

The repository audit is in [PROJECT_AUDIT.md](PROJECT_AUDIT.md). Each common engine has one owner: capture, packet decode, TCP tracker/reassembly, protocol parser, experiment manager, SQLite store and browser application. Third-spec code must extend these owners. Do not copy a TCP tracker into an individual research method.

New protocol engines are shared dependencies for multiple methods. Parser/model results, actual endpoint responses and field evidence remain separate records. Runtime status is finalized by the integration test reports, not this source audit.
