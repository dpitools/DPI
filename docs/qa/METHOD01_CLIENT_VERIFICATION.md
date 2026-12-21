# Method 01 client verification — 2026-12-07

Implemented and verified locally:

- All Go packages: `go test ./...` passed.
- `go vet ./...` passed.
- Race checks for Method 01, capture and server packages passed.
- Frontend TypeScript check, 11 unit tests and production build passed.
- The Method 01 Playwright browser workflow passed against the compiled app
  running as the ordinary `xxx` user. It covered disabled live activation,
  simulation, PCAP analysis, flow comparison and download, with no page errors.
- Ordinary Cloudflare receipt Worker contract tests: 2 passed. No Worker was
  deployed and no Cloudflare account was changed.
- All three live client profiles A/B/C passed on an isolated direct veth link.
- All three profiles passed through an actual isolated WireGuard tunnel.
- Physical outgoing/incoming PCAPs were independent in direct mode. VPN mode
  added separate inner outgoing/incoming PCAPs and encrypted physical outer
  outgoing/incoming PCAPs. The raw send attempt and independently observed
  outgoing segment were recorded separately.
- The namespace QA helper cleaned up all namespaces and tunnel interfaces it
  created. It did not change host offloads, routes, firewall or existing VPNs.

Live evidence:

| Mode | Profile | Inner/physical test outgoing | Incoming | Outer outgoing | Outer incoming |
| --- | --- | ---: | ---: | ---: | ---: |
| DIRECT | A | 6 | 4 | — | — |
| DIRECT | B | 5 | 3 | — | — |
| DIRECT | C | 7 | 5 | — | — |
| VPN | A | 6 | 4 | 7 | 5 |
| VPN | B | 5 | 3 | 5 | 3 |
| VPN | C | 7 | 5 | 7 | 5 |

Reports and PCAPs are in
`data/method01-verification/{DIRECT,VPN}/{A,B,C}/`.
The observed counts are specific to these fixture runs, not expected values
for future public tests. Direct veth links are local QA substitutes for a
physical path; the VPN fixture uses genuine WireGuard encryption.

The generic echo socket was a temporary local test fixture. No separate Go
server product was created or installed on a destination. Public Iranian ISP
behavior, remote wire arrival, TCP acceptance, remote application delivery,
public VPN connectivity, and censorship bypass remain UNVERIFIED.

The preview app uses `http://127.0.0.1:18789/methods/1` with temporary local data
and live mode disabled. Configure a real authorized destination and capture
permissions using `README_METHOD01.md` before performing your own live tests.
