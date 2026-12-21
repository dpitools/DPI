# Cross-platform test report

| Check | Windows amd64 | Ubuntu 24.04 runtime |
| --- | --- | --- |
| Go unit/integration/full suite | PASS: final JSON log, 557 passing test entries | BLOCKED: no accessible Ubuntu environment |
| Build / vet | PASS | Linux amd64 cross-build PASS; Linux runtime vet/tests NOT_TESTED |
| Frontend type/unit/build | PASS: 11 unit tests | NOT_TESTED on Ubuntu |
| Chrome browser workflows | PASS: 6 workflows, real loopback capture/endpoints | NOT_TESTED |
| SQLite initialization/migration/reopen | PASS, including historical copy | NOT_TESTED |
| Live capture | Controlled Windows loopback PASS | libpcap permissions/runtime NOT_TESTED |
| Local HTTP/DNS/TLS/h2/QUIC | PASS in covered tests | NOT_TESTED |
| Race detector | BLOCKED: CGO_ENABLED=0, no gcc compiler found | BLOCKED / unavailable environment |
| Privileged namespaces/NFQUEUE | NOT_APPLICABLE as native Windows features; mocked/syntax ownership checks PASS | BLOCKED / NOT_TESTED |
| Real VPN tunnel lifecycle/path | NOT_TESTED | NOT_TESTED |

Commands `go test -race ./internal/experiment/...` and `go test -race ./...`
both exited 2 with `-race requires cgo`. `wsl --list --quiet` exited 1 with
Wsl/E_ACCESSDENIED. No compiler, WSL distribution, driver or package was installed
to bypass those limitations.

With process-local GOOS=linux, GOARCH=amd64, builds of cmd/medodpi,
cmd/client-agent and cmd/server-agent exited 0 and refreshed bin/linux-amd64.
These are cross-compilation results only. No Ubuntu kernel, libpcap, privileged
namespace, actual VPN connection or Linux packet delivery result is claimed.
