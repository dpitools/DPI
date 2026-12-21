# Expansion and regression test plan

Preserve the existing analyzer while extending typed research24-42. Test one independent case per ID, with malformed/bounded input and correct unsupported behavior. Every expectation must distinguish generated input, parser/model difference, real endpoint behavior and field evidence.

- Run Go unit/integration tests for packet/TCP/filter/capture/storage/VPN/server plus all new shared protocol packages; vet and race where the platform/compiler permits.
- Validate HTTP framing/Host/CLTE/chunks/h2c, safe DNS pointer/count/flags/UDP/TCP handling, shared TLS record/handshake boundaries and authenticated QUICv1 Initial/frame/CRYPTO data. Use independent RFC vectors and installed TShark where available.
- Verify original23 IDs/names and separate negative claims. Run each advanced24-41 manager case, preserving input/baseline/result/hash/SQLite evidence.42 must refuse unavailable migration instead of fabricating it.
- Run disposable loopback endpoint cases with known expected bytes and implementation/version. Record baseline and candidate separately; rejection is a valid observation, never fake application success.
- Exercise compatible additive migration with old history, schema aliases, direct lookups, parser comparison/evidence/dependency endpoints and cancellation/shutdown.
- Run frontend checks/tests/build and actual browser navigation, catalogue/detail, filtering, comparison, artifact/evidence views and disabled missing dependencies. Retest original live/import/detail/hex/stream/channel behaviors.
- Use only dedicated loopback traffic for live capture tests. Do not disconnect/reconfigure the user's VPN. Linux namespace and real provider/field tests remain blocked until their actual environments are available.

Final commands, output paths and measured limits are recorded by the final QA pass; baseline success does not count as a new-feature pass.
