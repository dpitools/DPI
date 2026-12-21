# Linux runtime and live-method status

Date: 2026-12-05

## Current result

The Linux native executable builds successfully and is available at `bin/medodpi`. It was built with Go 1.26.11 from the existing embedded frontend and the project's local Go module cache. The source snapshot has no `.git` directory, so the build used `-buildvcs=false`. `scripts/build.sh` now adds that flag only when Git metadata is absent, avoiding the same failure for source archives.

The executable reached application startup, but this environment denied binding to `127.0.0.1:8787` (`socket: operation not permitted`). The API health endpoint and GUI therefore could not be checked here. Start the binary on the desktop from the project directory with:

```bash
./bin/medodpi --open=false --listen=127.0.0.1:8787 --data=./data
```

Then open `http://127.0.0.1:8787` in a browser. The existing `./data` directory is retained; no database, capture, or VPN profile was deleted.

## Test evidence

- `go test ./...` ran with the local module cache. Tests that require loopback TCP/UDP listeners failed because socket creation is denied in this environment. This prevents validation of local-endpoint methods and the HTTP server here.
- The targeted offline suite passed the all-57 file/registry mapping check and offline behavior tests for methods with offline modes. Method 42 requires a local QUIC transport test, which the socket restriction prevents. These tests validate implementations and artifacts; they do not establish live DPI effectiveness.
- Method 1 live-probe packet tests passed; Linux app/client/server binaries built; the client agent also cross-compiled for Windows. Live lab execution was not run because it requires a privileged owned-namespace setup and raw-packet sockets.
- Focused `go vet` for changed packages, `bash -n` for the build/lab scripts, and `./bin/medodpi --help` passed. Full `go vet ./...` could not traverse the permission-restricted existing `data/experiments` directory; it was left untouched.
- `npm run lint` passed. `npm run test` could not start because the installed dependencies omit `@rollup/rollup-linux-x64-gnu@4.69.3`; the network restriction prevented installing that optional package. The embedded frontend bundle was not rebuilt, so the source-level UI additions are not yet in `bin/medodpi`.
- Native runtime health, browser rendering, capture permissions, provider discovery, VPN routes, and Direct-versus-VPN traffic were not verified in this sandbox.

## Live DPI capability

No registered method currently modifies live browser traffic. The method runner supports offline analysis, deterministic simulation, and selected controlled local-endpoint experiments. Passive capture and a VPN process/interface observation do not make those results a live DPI test. Consequently, there is no supported method that can currently be reported as passing DPI over either Direct or VPN traffic.

Method 1 now has a separate `client-agent --method=1` path for the owned Linux lab. It uses an observed TCP handshake/window, sends the method-built segment to the fixed private lab server, and checks whether normal application bytes still round-trip. The lab runner is not integrated with the browser experiment API, was not executed here, and contains no censorship appliance. It cannot establish ISP or VPN bypass effectiveness. Methods 2–57 still do not have equivalent live adapters.

The existing VPN integration can observe providers, interfaces, routes, and capture channels, but actual provider lifecycle and route verification remain machine- and configuration-dependent. Test those only after the application is running on the desktop with the relevant VPN already configured. Do not treat a simulated result, a captured packet, or a local endpoint response as a Direct/VPN DPI pass.

The VPN Manager now includes a Linux destination route lookup for an IPv4/IPv6 literal. Unit tests validate route parsing and input rejection. The kernel lookup itself could not run here because opening the route netlink socket is denied in this environment.

**Status: PARTIALLY VERIFIED.** Native build and offline method tests passed; runtime network checks and live traffic processing remain unverified or unimplemented.
