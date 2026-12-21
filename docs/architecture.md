# MedoDPI browser architecture
Authority: `how you create this app.txt` (browser revision). The original workbook defines the method numbering, ownership and evidence boundaries. No Wails or desktop framework.

```mermaid
graph TD
 Browser[React + TypeScript browser] --> REST[Authenticated REST / batched SSE]
 REST --> Service[Go application service]
 CLI[Go CLI] --> Service
 Service --> Capture[Passive capture / disk archive]
 Capture --> Decode[Shared gopacket decoder]
 Decode --> Flow[Shared bidirectional TCP engine]
 Flow --> Stream[Bounded stream reconstruction]
 Service --> SQLite[SQLite metadata]
 Service --> Research[23 source-derived method modules]
 Research --> Emulator[Independent simulated DPI state]
 Research --> Lab[Verified Linux namespaces / controlled agents]
 Service --> TShark[Optional advanced dissection]
```

Go serves embedded Vite assets on 127.0.0.1:8787. A random session secret protects all API requests; same-origin session bootstrap is protected by Host and Origin checks. Mutations require a token header. No CORS wildcard. SSE batches metadata and status; raw bytes are retrieved separately on selection. Full packet payloads stay in capture files, not SQLite.

Packet observations, inferred TCP states, simulated DPI state and actual endpoint bytes are separate evidence classes. Live capture has no transmit function. Source/kernel drop counters unavailable from the backend stay unknown. The Go decoder and TCP tracker are shared across imports, passive capture and research. The browser does not decode packets.

The backend retains a bounded packet window, bounded flows and bounded stream segments; full captures remain on disk. PCAP imports stream through the same processor. TShark is optional, never required for offline parsing. Linux laboratory operations are distinct from passive capture and must verify namespace ownership and topology before active execution.

Database: settings(key,value), captures(id,path,created,metadata), experiments(id,method,created,result), methods(id,descriptor). All mutable files are rooted in the configured data directory. HTTP requests cannot open arbitrary server filesystem paths. File import is an upload.

## VPN and traffic-path components

```mermaid
graph TD
 UI[Browser VPN Manager] --> V[VPN manager / explicit confirmation]
 V --> A[Independent installed-client adapters]
 V --> D[Process / driver / route observations]
 V --> P[Protected profile files]
 V --> DB[Non-secret SQLite metadata]
 V --> IC[Inner passive capture channel]
 V --> OC[Outer passive capture channel]
 IC --> Shared[Shared decoder / TCP engine]
 OC --> Shared
 IC --> Correlation[Session / time correlation ID]
 OC --> Correlation
 D --> Path[Conservative path inference / UNKNOWN]
```

The shipped portable analyzer, offline fixtures and simplified models are not a completed active Linux research harness. LiveStatus remains NOT_IMPLEMENTED for all numbered methods. Capture-only operations never call VPN lifecycle controls or experimental transmission.
