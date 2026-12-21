# Shared parser-differential engine

`internal/protocol/differential` provides a reusable comparison layer for HTTP, DNS and other protocol interpretations. It has no packet injector, flow tracker, experiment manager or database of its own.

The `ParserProfile` interface identifies its name, protocol and implementation version, and parses with a context. `Result` exposes protocol, parser identity/version, completeness, boundaries, original implementation fields, optional semantic normalization, unconsumed bytes, errors, warnings and an evidence label.

`Run(ctx, input, profiles...)` validates a maximum 1 MiB artifact and eight profiles, checks cancellation between parser calls, and compares their results. Adapter parsing also checks cancellation before work. Individual native parsers have bounded synchronous work; context cancellation does not interrupt an already-running library call mid-instruction.

`Compare(input, results...)` stores SHA-256 and length of the unchanged original artifact, preserves all parser results, and reports differences with both parser names and exact JSON field paths. Comparisons traverse sorted keys for reproducibility. Parser identity, implementation/version strings and warning text do not independently count as semantic divergence. Boundaries, protocol, normalized fields (or original fields when normalization is absent), errors, completeness and unconsumed bytes are compared. Output is capped at 512 differences with an explicit truncation flag.

Original observations remain in `Results`; normalized data never replaces the test artifact or original fields. Callers store the artifact separately with the returned SHA-256. A report that has different models but equivalent interpretations yields zero differences.

Tests exercise exact Host-field attribution, stable original-artifact hashing, metadata exclusion and output/input bounds. HTTP and DNS tests independently verify both divergent research cases and semantically equivalent valid controls.

Evidence is a comparison of specified parser implementations/models. Endpoint acceptance, application success, a DPI-model decision and real-network censorship resistance must be recorded separately. A difference alone establishes none of those later outcomes.
