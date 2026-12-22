# MedoDPI

[![DPI CI](https://github.com/dpitools/DPI/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/dpitools/DPI/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Manual Firefox workflow:** open **Live browser and VPN testing** → **Use your own Firefox through the local proxy**. Start the local HTTP proxy (default `127.0.0.1:18080`), configure Firefox to use it for HTTPS, select a method or compatible TLS chain, and check the page yourself. Includes unchanged-traffic baseline, explicit VPN upstream/tunnel selection, STOP, captured connection evidence and reports. See [the Firefox proxy guide](docs/MANUAL_FIREFOX_PROXY.md). Outer VPN TCP processing remains a separate Method 3 experiment; this is not full zapret feature parity.

Receiver-side adapters for **14–19 and 23** are now available on Linux, bringing
the total to **49 methods with browser adapters**. These support DIRECT and
routed VPN_TUN paths, with method-specific diagnostic limits. See the
[December 13 receiver verification and rebuilt artifacts](docs/qa/BROWSER_RECEIVER_ADAPTERS_2026-12-13.md).

Method 01 now has a dedicated **client-only live experiment workspace**, passive receive-window analysis, offline scenarios and optional capture comparison. See [README_METHOD01.md](README_METHOD01.md) for destination allowlisting, independent incoming/outgoing physical and VPN captures, permissions, execution and verification. No destination agent is required; Iranian DPI behavior remains unverified.

Localhost browser application for real passive packet analysis and a source-derived DPI research workbench. Go serves the compiled React/TypeScript frontend. No Wails, Electron, desktop window framework, external UI assets, telemetry, or Node server at runtime.

**Release state:** working analyzer, offline research workbench and selected Linux browser adapters, with limits documented in the [December 12 verification report](docs/qa/BROWSER_ADAPTER_VERIFICATION_2026-12-12.md). Method 01 has a separate allowlisted client live API and UI; its profiles A/B/C passed isolated direct-link and real WireGuard tests. The legacy fixed-address namespace agent remains available separately. The complete research/VPN product described in the specifications remains unfinished. Current DPI effectiveness and external VPN provider lifecycle were not measured by the browser adapter tests. See [feature-status.md](docs/feature-status.md) before treating a capability as supported.

## Run the Windows build

See [HOW TO RUN THIS APP](HOW%20TO%20RUN%20THIS%20APP.md) for startup commands,
GUI instructions, experiment workflows, and individual recipes for all 57 methods.

Double-click **`start.cmd`** in this folder, or run:

```powershell
.\bin\medodpi.exe --data=.\data
```

The application opens `http://127.0.0.1:8787`. It does not start capture or change a VPN automatically. Node.js is not needed to run the compiled binary.

Custom address or no automatic browser launch:

```powershell
.\bin\medodpi.exe --listen=127.0.0.1:8788 --data=.\data --open=false
```

For Linux, run the native binary as your normal desktop account with `./bin/medodpi --open=false --data=./data`. Open `http://127.0.0.1:8787` in a browser. The rebuilt Linux binary passed API, embedded UI and actual Chromium/capture checks. Browser adapters require Linux; the Windows executables retain the analyzer and supported offline/local workflows.

## Working functionality

The research catalogue contains **57 registered methods**, each with its own
`methodNN.go` implementation. Methods 55–57 cover TCP urgent/OOB interpretation,
client SYN-data, and directional MSS/segmentation analysis. They support offline
fixtures and imported PCAPs, plus Linux browser adapters for selected urgent/OOB
and client-MSS variants. Method 56 exposes only no-SYN-payload controls; SYN-data
and peer application/segmentation controls remain unavailable. See the
[browser adapter verification and variant limits](docs/qa/BROWSER_ADAPTER_VERIFICATION_2026-12-12.md).
Methods 47–54 cover TCP segmentation, IP fragments, IPv6 extension headers, UDP
boundaries, TLS record injection/framing/SNI structure, and HTTP Host segmentation.
See [the current QA report](docs/qa/FINAL_DEBUGGING_REPORT.md) for validation and
endpoint limitations. The earlier expansion report records the historical
54-method state.

- Real passive capture through installed dumpcap/libpcap or dumpcap/Npcap; interface discovery and BPF capture filters. Promiscuous mode is off unless explicitly selected.
- Streaming PCAP/PCAPNG import. Bounded decoded-packet and flow retention; full source captures stay on disk. No fabricated traffic populates the interface.
- Virtualized packet table; protocol tree; field-to-byte highlighting; hex/ASCII; marked-packet export; retained matching-packet PCAP/PCAPNG export; complete original-archive download.
- One Go decoder and one shared bidirectional TCP tracker. Handshake observations, directional window scaling, wrap-aware sequences, timestamp observations, retransmission/overlap annotations, missing data and first/last-arrival stream policies.
- Native DNS, HTTP/1.x, TLS record/ClientHello metadata, SSH identification, STUN cookie and conservative QUIC long-header candidates, plus gopacket link/network/transport decoding. Optional TShark supplies extended dissection and archive-wide Wireshark display filters.
- Go TLS handshake reconstruction across records; protected import of user-provided TLS key logs for compatible optional TShark workflows. No arbitrary TLS/VPN decryption is claimed.
- All **57 registered method descriptors**, 22 packet-fixture builders for the original methods and method 12's expiring, profile-matched selection framework. Offline model repetitions, PCAP fixtures, SQLite history and reports remain separate from live endpoint results.
- A dedicated Linux Method 01 client workspace runs selected profiles A/B/C against configured authorized IPv4 destinations, with independent incoming/outgoing physical and VPN captures, construction/send/capture evidence, offline simulations and reports. No remote agent is required. Local verification does not establish Iranian DPI behavior; remote TCP/application acceptance remains unverified from client evidence alone.
- Five separate offline negative-conformance modules. Unsupported bypass claims remain unsupported even when a structural test passes.
- VPN Manager: installed-provider/process observations, native tunnel-driver/WireGuard observations where accessible, route snapshots, attributable loopback listeners, protected profile import, explicit-confirmation controls for managed providers, session metadata and independent inner/outer capture channels with correlation IDs.
- Authenticated REST, CSRF/Origin/Host checks, batched SSE, local SQLite metadata, preferences and JSON/CSV reports.

## Capture dependencies

Windows live capture requires **Npcap** and **dumpcap**, normally supplied by a Wireshark installation. This build detects standard Wireshark paths as well as PATH. The backend does not silently install a driver or elevate itself. Missing/denied capabilities are shown explicitly. Offline decoding does not require TShark.

On Ubuntu, install the capture and lab tools appropriate for your system:

```bash
sudo apt install wireshark-common tshark libpcap0.8 iproute2 nftables ethtool tcpdump curl
```

Configure capture permissions using your distribution's supported dumpcap/wireshark group mechanism. **Do not run the browser service as root.** The separate lab scripts need network-administration privileges. Kernel namespaces, NFQUEUE and AF_PACKET are not Windows features.

The selected TCP browser adapters also need file capabilities on the Linux
application. The delivered Linux binaries are configured; after rebuilding or
copying, restore them for the copy you run:

```bash
sudo setcap cap_net_admin,cap_net_raw+ep ./bin/medodpi
```

## Build and test

Go 1.26+ and Node.js 22+ are required for development. Exact installed frontend dependency versions are in `frontend/package-lock.json`; Go dependencies are pinned by `go.mod`/`go.sum`.

Windows:

```cmd
scripts\build.cmd
```

On Ubuntu, install `build-essential` for the cgo-based `afpacket` capture backend and use a native Linux Go toolchain. From Windows, run this inside Ubuntu under WSL. The Windows script builds and hashes only Windows executables.

```bash
make build-linux
```

This runs `bash scripts/build.sh` and verifies `bin/SHA256SUMS` from the project root. On Linux amd64 the manifest covers the native binaries, their `bin/linux-amd64/` copies and Windows executables. Use the same Go, C compiler, system libraries and Node/npm versions for repeat builds.

Manual checks:

```bash
go test ./...
go vet ./...
cd frontend
npm ci
npm run lint
npm run test
npm run build
```

`npm run lint` currently runs strict TypeScript checking, not an ESLint rule set. Browser integration tests use Playwright and a dedicated port-filtered loopback HTTP service; they do not exercise or change an existing VPN.

For frontend development:

```bash
go run ./cmd/medodpi --open=false --dev-origin=http://127.0.0.1:5173 --data ./data
cd frontend
npm run dev
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to the same Go backend. Production serves the embedded bundle directly from Go.

## Data and limits

Data stays under the selected `--data` directory. SQLite contains metadata and non-secret references, never packet payloads or private keys. Captures and experiment PCAPs remain separate files. VPN profiles and TLS key logs use restricted local files: Linux owner permissions and native Windows ACLs. OS keychain integration is not implemented.

The packet workspace retains at most 12,000 decoded packets and an estimated 64 MiB packet-retention budget per channel. The flow tracker retains 256 flows and up to 128 KiB of segments per direction. Evictions, incomplete streams, unknown capture-backend drops and storage failures are visible. This is **not** a fully disk-indexed million-packet database: native display queries and selected exports address the retained window. Download the original archive for all packets; archive-wide filtering/dissection can use optional TShark. Random-access indexing and rotation remain open work.

Inspecting an observed SYN, reset, timestamp or route does not prove the endpoint's internal state or that censorship was bypassed. Model results are not live endpoint results. An inner VPN flow is not the encrypted outer tunnel. A running process is not proof of a connected VPN or system-wide proxy use.

## Research and remaining work

The authoritative technical source is `../packet_level_dpi_step_by_step_go_workbook.docx`. The two `.txt` files in this folder define product requirements and remain untouched.

The original workbook's 2017/2020 observations do not establish present ISP effectiveness. This implementation makes no current censorship-bypass claim.

Read:

- [Architecture and component graph](docs/architecture.md)
- [Method dependency matrix](docs/methods.md)
- [Feature and limitation report](docs/feature-status.md)
- [API and event model](docs/api.md)
- [Platform compatibility](docs/platforms.md)
- [Laboratory instructions](lab/README.md)
- [VPN design and recovery notes](docs/vpn.md)
- [Verification record](docs/verification.md)
