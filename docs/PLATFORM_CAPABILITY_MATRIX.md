# Platform capability matrix

| Capability | Windows audit environment | Ubuntu 24.04 target |
|---|---|---|
| Go browser service/SQLite/offline parsing | Existing baseline tested; expanded code awaits regression suite | Must build and run with equivalent protocol tests. |
| Passive capture | Installed Npcap/dumpcap loopback previously exercised | libpcap/dumpcap and capture permission required. |
| HTTP/DNS/TLS/QUIC offline parsing | Intended cross-platform, no elevated privilege | Same shared parsers. |
| Linux namespaces/veth/NFQUEUE | Unavailable natively; WSL listing returned access denied | Requires native tools, kernel support, ownership checks and narrow privileged helper. |
| Active method response-path transformations | Disabled, not implemented | Not complete until interception and controlled endpoint tests pass. |
| VPN inventory | Read-only observations supported; unknowns retained | Native ip/wg/process observations; policy routing still requires caution. |
| QUIC migration transport | Missing real supported transport adapter at expansion baseline | A migration-capable transport plus cooperating endpoint and path validation is required. |
| Field effectiveness | No field measurements performed | Requires authorized network/path/protocol/time-specific trials; no universal guarantee. |

Capabilities must be detected at runtime. A cross-compiled binary is not Linux runtime validation.
