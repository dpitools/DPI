# VPN capture validation

The existing actual Windows browser baseline exercised dedicated loopback passive capture. It did not validate simultaneous physical/tunnel capture, provider lifecycle or packet correlation across encryption.

Independent inner/outer pipelines, shared correlation identifiers and metadata are implemented; true two-adapter/provider-path validation remains pending. Fake-provider lifecycle tests establish manager behavior only. Unknown transfer counters are unavailable observations and must not be shown as measured zero.

Current records: `../vpn.md`, `../bug-audit.md` and the final `../VPN_TEST_REPORT.md` when produced by the main QA pass. No production VPN was reconfigured as part of this expansion.
