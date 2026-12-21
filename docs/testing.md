# Tests and reproducibility

- `go test ./...`: packet/checksum/TLS, malformed input, sequence wrap, receive-window boundaries, directional handshake/scale, flow generations/retention, overlap policies, PCAP/PCAPNG import/export, filter errors, source-registry coverage, individual fixture builders/counts/roles, simulated trials/cache selection, negative conformance, VPN hooks/private file import, route uncertainty, CSRF/Host/Origin, SSE and installed optional TShark integration.
- `go vet ./...`: Go static checks.
- `cd frontend && npm run lint`: strict TypeScript checking.
- `cd frontend && npm run test`: real empty states and evidence formatting; no fake UI traffic.
- `cd frontend && npm run build`: production assets embedded in Go.
- `cd frontend && npm run test:browser`: builds the current frontend and a disposable Go backend, uses a fresh data directory and free localhost port, runs Playwright, and shuts down that backend. Install the default test browser once with `npx playwright install chromium --only-shell`. `MEDODPI_BROWSER` can select an alternative Chromium executable. The live capture tests use only dedicated loopback HTTP/TCP service ports; the VPN transport control test mocks its start/stop endpoints.
- `go test -race ./...`: backend concurrency checks. Opt-in network laboratory suites remain skipped unless explicitly enabled.

## Browser test service

The recommended command on Linux and Windows is `npm run test:browser` from `frontend`. It rebuilds the source under test and requires Go as well as Node.js. It does not reuse `bin/medodpi` or `bin/medodpi.exe`, which may contain an older embedded frontend.

To use a manually started backend instead, first build it with `scripts/build.sh` (Linux) or `scripts\build.cmd` (Windows), then supply its address:

```powershell
.\bin\medodpi.exe --open=false --listen=127.0.0.1:18788 --data=.\testdata\fresh-browser-run
# In another terminal:
cd frontend
$env:MEDODPI_TEST_URL='http://127.0.0.1:18788'
npx.cmd playwright test
```

Use a new empty directory for each run because the initial-state test correctly expects no earlier observations. The suite exercises dumpcap/libpcap on Linux and Npcap on Windows; the live tests require loopback capture permissions. Explicit offline research fixtures are tested separately.

The decoder microbenchmark is `go test -run '^$' -bench BenchmarkDecode -benchmem ./internal/packet`. It uses a small fixed HTTP fixture. Its result is not a sustained live-capture throughput claim, nor a benchmark of every protocol or disk configuration.
