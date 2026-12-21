# Bug audit and executable rebuild — December 13, 2026

The primary review and three parallel reviews fixed the confirmed defects below.
Every functional fix has regression coverage; passing these checks does not
establish that every possible defect has been found.

| Area | Confirmed defect and correction |
| --- | --- |
| Capture import | PCAPNG timestamp resolutions could cause a decoder divide-by-zero. Short options and statistics metadata could be accepted or decoded using stale bytes. Blocks, options, interfaces and timestamp precision are checked before decoding. |
| Capture allocation | Direct streaming PCAPNG and three older PCAP analysis/import readers trusted advertised allocation sizes. Packet allocation now has the existing 1 MiB bound. |
| Capture truncation | A complete record header followed by no packet body was treated as clean EOF. PCAP/PCAPNG now return a truncation error and a failed import preserves the previous capture. |
| IPv6 | Atomic fragments were pooled into unrelated reassembly queues and extension parsing stopped early. Atomic datagrams stay independent and extension traversal continues. |
| HTTP/2 | Request trailers without END_STREAM allowed later DATA. Invalid trailer framing is rejected. |
| QUIC | Frame offsets plus lengths, stream counts and empty NEW_TOKEN values lacked semantic bounds. Invalid frames are rejected. |
| Fixture encoder | Invalid IPv4 option lengths could panic, TCP option checks used declared sizes instead of serialized sizes, and corrupt-checksum variants could change unrelated IPv6/IPv4-option bytes. Header bounds and checksum offsets now use actual framing. |
| HTTP proxy | 103 Early Hints could discard the final response. The proxy consumes a bounded informational sequence and relays the final response. |
| Capture metadata | Imports inherited an earlier experiment/VPN context. Import resets attribution to the selected capture channel and restores the old context on failure. |
| Paths | Valid files in a directory named ..captures disappeared on restart; Method 1 containment mishandled Windows separators. Native path containment now handles both cases. |
| Cancellation | Browser preflight DNS and blocked-report storage could wait beyond cancellation. Both use bounded request contexts; successful result commits remain terminal. |
| Browser packet scope | Packet adapters processed Chromium background destinations, causing an actual method 47 evidence failure despite the selected page loading. Packet adapters accept only the configured target authority; capture proof remains required. |
| Manual Firefox | Nonreceiver packet methods did not collect or submit the exact target required by the backend. Capability metadata and the controls now require and send it. |
| API and startup | Caller AbortSignals disabled request deadlines; response-body reads were outside the deadline; startup did not retry. Deadlines cover both phases, cancellation propagates, and startup reconnects. |
| UI state | Stale polls/start responses could overwrite proxy state, settings could change during a compatibility request, STOP could disappear when one status source failed, and old Method 1 comparisons remained visible. Requests and state now follow the active operation and selection. |
| Windows checks | Portable VPN transport tests referenced functions compiled only on Linux. Pure packet transformations are now portable; platform interception remains Linux-only. |
| Build | The old medodpi-check.exe alias and SHA256SUMS were not refreshed. Both build scripts refresh the alias when present and regenerate checksums; the Windows script also handles source archives without Git metadata. |

## Verification

| Check | Final result |
| --- | --- |
| Full Go tests and native vet | PASS through the final release build. |
| Full Go race suite | PASS; focused final capability/capture/server regressions also passed. |
| Windows amd64 vet | PASS, including Windows-specific test compilation. No Windows runtime was available. |
| Frontend | PASS: clean dependency installation, TypeScript, all 19 unit tests and production bundle. |
| Cloudflare worker | PASS: both existing tests. No worker change was needed. |
| Playwright | PASS: all 23 tests against a backend freshly compiled with the final embedded UI. |
| Actual Chromium pipeline | PASS: all 36 cases, comprising 28 TCP/TLS/proxy/STOP cases and eight HTTP/3 cases, as desktop UID 1000 with the browser sandbox enabled. |
| Released Linux executable | PASS: startup/authentication/embedded assets plus nine actual Chromium/capture runs, methods 39, 6, 14–19 and 23. Capture stopped and the owned backend exited cleanly. |
| Fuzz checks | PASS: at least 30,000 executions each for capture input, IP, HTTP, QUIC, DNS and TLS parsers. |
| Artifacts | PASS: four Windows PE32+ amd64 executables, three native binaries and three matching Linux copies; all ten SHA256 digests verify. |

The first broad browser laboratory run exposed the method 47 scope defect.
After its correction, the complete 36-case run passed. Current host routes
matched the observed route snapshot afterward, and no temporary MedoDPI browser
nftables tables remained. External VPN provider lifecycle and remote ISP/DPI
effectiveness were not tested. Existing browser adapter platform/variant limits
still apply: Linux interception is unavailable in the Windows executables.

## Deliverables and evidence

- Windows: `bin/medodpi.exe`, `bin/client-agent.exe`, `bin/server-agent.exe`, and refreshed `bin/medodpi-check.exe` application alias.
- Linux: `bin/medodpi`, `bin/client-agent`, `bin/server-agent`, with matching copies in `bin/linux-amd64/`. Both application copies retain `cap_net_admin,cap_net_raw=ep` and belong to the desktop account.
- [Artifact sizes, metadata and SHA256 manifest](BUGFIX_ARTIFACTS_2026-12-13.json) and [checksums](../../bin/SHA256SUMS).
- [Final logs](bugfix-2026-12-13-logs/) and [actual browser reports and captures](bugfix-browser-evidence-2026-12-13.tar.gz).
- [Source changes](BUGFIX_SOURCE_CHANGES_2026-12-13.diff). The initial source snapshot is `.cache/bug-audit-20261213/source-before.tar.gz`; additional intermediate logs are in the same directory.

Start Windows with `start.cmd` or `bin\medodpi.exe --data=.\data`.
Start Linux as the desktop user with `./bin/medodpi --open=false --data=./data`.
