# Packet capture accuracy

Status: PARTIALLY VERIFIED. Existing capture manager, reader, preflight and
export code were inspected. No capture driver or network settings were changed.

Windows browser workflow actually selected the discovered loopback adapter,
applied `tcp port 28994`, requested a three-second passive capture, generated
three HTTP requests to a dedicated loopback server, observed packets, stopped,
inspected TCP fields and followed the stream. It passed in the rebuilt app.
The final archive record scan is recorded in capture-roundtrip-20261205.json;
it checks complete record boundaries, captured/original lengths and a hash.

| Area | Evidence | Status / limit |
| --- | --- | --- |
| Provider identifiers | Interfaces retains dumpcap ID and available native metadata | Loopback discovery/start PASS; every Ethernet/Wi-Fi/USB/VPN/down adapter NOT_TESTED |
| Import failure | Existing malformed/cancelled import tests retain the previous capture | PASS |
| Capture archive | Complete-record writer, stopping/closing, source archives retained | Controlled capture PASS; power loss/disk exhaustion not exhaustively tested |
| PCAP/PCAPNG | Existing capture and server round-trip, selected export and mixed-link tests | PASS in covered fixtures; every PCAPNG option/link/section combination NOT_TESTED |
| Queue/retention | Ring limits 12,000 packets / estimated 64 MiB; flow limit 256 and per-direction segment bounds | Eviction behavior tests PASS; sustained overload throughput NOT_TESTED |
| Accounting | Stats exposes observed bytes/packets, decode errors, warnings, display eviction, pipeline/storage failures, flow eviction; BackendDrops is nullable | Unknown backend loss stays unknown; no unsupported measured-zero claim |
| Timestamps | nanosecond PCAP writer; source capture info retained through tested exports | Fixture precision/round-trip covered; every hardware clock condition NOT_TESTED |
| Checksums/offload | Native TCP status keeps invalid-or-TX-offload ambiguity; fragmented/truncated data stays unverified | Covered decode tests PASS; no physical wire checksum/offload validation |
| Capture-point meaning | Channel/context identifies user-assigned direct/inner/outer observations | No proof of real VPN routing or inner/outer packet equivalence |

The application is a bounded retained-window analyzer with complete source files
on disk, not a full disk-indexed packet database. Live capture remains passive.
