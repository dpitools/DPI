# Unified MedoDPI architecture

The existing localhost Go service serves one embedded React/TypeScript/Vite application at127.0.0.1:8787 by default. REST and SSE share local session/Host/Origin/CSRF protections. Third-spec work is additive; there is no second packet engine, experiment manager, database or frontend.

```mermaid
graph TD
 B[Existing browser] --> API[Authenticated REST and SSE]
 API --> Capture[Primary / inner / outer passive capture]
 Capture --> Packet[Shared gopacket decoder and original bytes]
 Packet --> TCP[Shared flow / serial arithmetic / reassembly]
 TCP --> Protocol[Shared HTTP / DNS / TLS analysis]
 Packet --> QUIC[QUIC v1 Initial and frame analysis]
 API --> Registry[Stable catalogue 1-42 and dependencies]
 Registry --> Manager[Existing experiment manager]
 Manager --> Diff[Common parser comparison]
 Diff --> Protocol
 Diff --> QUIC
 Manager --> Local[Disposable loopback HTTP / TLS endpoints]
 Manager --> DB[Existing SQLite records and additive views]
 Manager --> Files[Original input / baseline / PCAP / analysis / hashes]
 API --> VPN[Installed-client VPN observer/controller]
 VPN --> Capture
```

The capture managers observe live traffic passively and archive the complete capture; retained native queries are bounded. Protocol comparisons operate on preserved input bytes. A synthetic PCAP is labeled as a generated fixture. An actual local endpoint observation identifies its implementation/version and hashes separately. Neither becomes a field result.

The Linux namespace helper and controlled agents remain a separate privilege boundary. Live client/server interception is incomplete and cannot be invoked through an ordinary capture. Method42 requires real QUIC transport migration and endpoint path validation; passive CID/path sightings do not satisfy that dependency.

Source ownership and capabilities are in `COMPONENT_DEPENDENCIES.md` and `PLATFORM_CAPABILITIES.md`. The original architecture is retained in `../architecture.md`.
