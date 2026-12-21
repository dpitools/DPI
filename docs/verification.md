# Verification record

Verified on December 4, 2026 in the supplied Windows workspace. Requirements are the updated browser-only leader file and the additional mandatory VPN module. Those source files and the original DOCX were read, not modified.

## Passing checks

- Backend: **26 individual Go test cases**, no failures (`go test -count=1 -json ./...`). Raw results: backend-test-results.jsonl.
- `go vet ./...`: passed.
- `go mod verify`: all downloaded modules verified.
- Frontend strict TypeScript (`npm run lint`), three frontend component tests, and Vite production build: passed.
- Actual Chrome browser end-to-end workflow: **1 passed**, zero failures. Raw result: browser-test-results.json. Reproducible launcher: `node scripts/test-browser.mjs`.
- Native optional TShark dissection and archive filtering integration tests passed against the installed TShark.
- Windows amd64 executable produced with embedded React assets: `bin/medodpi.exe`.
- Linux amd64 executable and controlled baseline agents cross-compiled with CGO disabled. These are build checks, **not Linux runtime validation**.
- Build hashes: build-hashes.json.

## Actual network evidence

The controlled API workflow discovered 14 capture interfaces and captured 53 real packets through Npcap loopback with the BPF filter restricted to a dedicated local test-service port. It observed four flows, inspected both stream directions, saved a 4,988-byte PCAP and reopened all 53 packets. Zero application-pipeline/storage failures were observed in that test; kernel/backend drop counts remained unknown. See runtime-test.json. The Chrome workflow separately repeated real port-filtered loopback capture, packet field/byte selection, native-filter validation, stream follow, model trial, saved fixture import and VPN inventory/interface pages. It did not connect/disconnect a user VPN.

Screenshots are real browser outputs: browser-dashboard.png, browser-analyzer.png, browser-vpn.png. The analyzer screenshot displays an explicitly generated offline research fixture only after the test selected Run offline model trial and Inspect fixture. The empty overview does not contain fabricated traffic.

## Measured decoder microbenchmark

```text
goos: windows
goarch: amd64
pkg: medodpi/internal/packet
cpu: 13th Gen Intel(R) Core(TM) i7-13650HX
BenchmarkDecode-20    	  311385	      3872 ns/op	  24.54 MB/s	    5747 B/op	      84 allocs/op
PASS
ok  	medodpi/internal/packet	1.258s
```

This small fixed-packet benchmark does not establish sustained capture throughput, every-protocol performance, million-packet indexing, or Linux performance.

## Boundaries

All numbered research live-execution statuses remain NOT_IMPLEMENTED. Offline fixtures, independent source-derived builders, model comparisons and expiring simulated-measurement selection are working. Model repetitions do not prove endpoint acceptance, a historical mechanism's full reproduction, or current ISP effectiveness.

The Linux lab scripts and agents need Linux execution and safety validation. No real Linux namespaces, NFQUEUE transforms or public-network DPI experiments ran here. No existing VPN was connected, disconnected or reconfigured. Provider process/route discovery and protected test-profile storage were exercised; complete native VPN lifecycle/recovery, actual simultaneous inner/outer adapter capture and Android integration are not validated.

Read feature-status.md for the full remaining work. This release must not be presented as the completed master-specification product.

## Files and milestones

Created Go modules under internal/packet, tcp, flow, capture, displayfilter, storage, platform, experiment, laboratory, vpn and server; Go launcher/baseline-agent commands; React pages/components/services; independent source-derived research descriptors/builders; Linux helper scripts; build/launch scripts; tests; API, architecture, methods, compatibility, VPN, installation/run and verification documentation. The full source is in this folder; compiled Linux/Windows artifacts are under bin.

Browser foundation, offline analyzer, passive Windows capture and shared TCP engine pass the above checks. Research active-execution milestones, full Linux lifecycle and full VPN comparison milestones remain open; see feature-status.md. No milestone is completed merely by adding a descriptor or UI page.

## Exact launch command

From this directory on Windows:

```powershell
.\bin\medodpi.exe --data=.\data
```

Or double-click `start.cmd`. The local browser opens http://127.0.0.1:8787. Startup does not start capture or change a VPN.
