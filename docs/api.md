# REST API, packet events and database model

Default origin: `http://127.0.0.1:8787`. Production assets and API use one Go process. Go DTO property names use **PascalCase** as shown below. Error envelopes use `error.code` and `error.message`.

## Local session and request security

`GET /api/v1/session` returns `{ "Token": "random-per-process-value" }` and an HttpOnly SameSite=Strict local cookie. `GET /api/v1/health` is a non-sensitive health response. All other endpoints require the session cookie or `X-Medo-Token`. State-changing endpoints also require the correct `X-Medo-Token` header. Host must be localhost/loopback; foreign Origin is rejected. Development can allow one exact `--dev-origin`. There is no wildcard CORS. The token is never put in a URL.

All errors have the form:

```json
{"error":{"code":"Bad Request","message":"specific explanation"}}
```

Body decoding rejects unknown JSON fields. Normal JSON bodies are limited to 2 MiB; capture uploads to 512 MiB; imported VPN profiles to 1 MiB; TLS key logs to 2 MiB.

## Core routes

| Method | Path under /api/v1 | Shape / behavior |
|---|---|---|
| GET | /system/info, /system/capabilities | OS, architecture, Go, dependency paths, lab availability and explicit limitations |
| GET | /system/interfaces | Array of capture-interface DTOs: ID, Name, Description, MAC, Addresses, MTU, Index, Status, Backend, Permission, CaptureSupported |
| GET | /capture/status, /capture/stats | Stats DTO below |
| POST | /capture/start | Config below; starts a real passive capture |
| POST | /capture/stop | Stops the selected capture pipeline |
| POST | /capture/pause, /capture/resume | Pauses/resumes display, not capture |
| GET | /packets?filter=...&offset=0&limit=500 | `{Packets:[], Matching, Retained, Coverage}`; bounded retained window |
| GET | /packets?backend=tshark&filter=... | Optional archive-wide filter; table intersection stays within retained packets; adds ArchivedMatching |
| GET | /packets/{number}, /bytes, /details | `{Packet,Fields,Hex,CaptureLength}` |
| GET | /packets/{number}/dissection | Optional bounded TShark JSON; stopped archives only |
| GET | /packets/export?format=pcapng&ids=1,2 | Binary retained-packet export; optional native filter; mixed links require PCAPNG |
| GET | /flows | Array of Flow DTOs |
| GET | /flows/{id}, /tcp-state | Observed/inferred bidirectional flow state |
| GET | /flows/{id}/packets | Retained matching packets (bounded) |
| GET | /flows/{id}/stream?policy=first | Two directional Stream DTOs; `last` is also supported |
| GET | /flows/{id}/tls | Logical reassembled TLS fields, warnings and evidence; no fabricated byte offsets |
| GET | /statistics/protocols | Native per-packet classification counters |
| GET | /statistics/traffic | Up to 600 observed one-second buckets: Time, Packets, Bytes |
| GET | /statistics/conversations, /tcp | Retained flow list |
| GET | /statistics/endpoints, /dns, /tls | Current bounded packet snapshot for further analysis; not a complete timing database |
| GET | /files | Capture metadata array; private server paths are omitted |
| POST | /files/open?name=capture.pcapng | Raw file upload, stream decode, archive registration |
| POST | /files/save | Returns registered archive metadata; originals are already saved on disk |
| GET | /files/{id} | Download the complete registered source archive |
| GET | /methods, /methods/{id} | Source-derived descriptors, role, Source, Status, LiveStatus and Implementation |
| POST | /experiments/plan | `{Method,...Config}` -> descriptor and readiness; does not transmit |
| POST | /experiments/run | Config below; explicitly offline model execution only |
| POST | /experiments/cancel | Cancels a running model repetition loop |
| GET | /experiments, /experiments/{id} | Stored result DTOs |
| GET | /experiments/{id}/files/{name} | Only baseline.pcap or experiment.pcap from that existing record |
| GET | /negative-tests | Five independent structural/mathematical checks; unsupported claim status preserved |
| GET | /emulator/profiles | Configured model IDs, names and evidence limitations |
| GET | /laboratory/status | Linux availability, partial verification and exact missing requirements |
| POST | /laboratory/verify | Rechecks owned resources |
| POST | /laboratory/setup, /cleanup | Explicit 501: use the separate scoped Linux helper; never elevate the web process |
| GET/POST | /settings | Non-secret allowlisted preferences: theme, refresh, reassembly |
| GET | /reports/export?format=json | Metadata + retained flows + model results |
| GET | /reports/export?format=csv | Retained flow metadata |
| POST | /tls/keylog | Raw NSS key log; needs X-Medo-Confirm:true in addition to CSRF header |
| GET | /tls/keylog/status | Configured boolean, never keys |
| POST | /tls/keylog/remove | Confirmed protected-copy removal |

`channel=primary`, `channel=inner`, or `channel=outer` selects an independent capture/analysis pipeline. Channel names are user-designated observation roles, not proof of network routing.

### Capture start

```json
{"Interface":"eth0","Filter":"tcp port 443","Promiscuous":false,"Snaplen":65535,"BufferMB":16,"Duration":0,"PacketLimit":0}
```

Stats include State, Error, FileID, Interface, Packets, Bytes, DecodeErrors, DisplayEvicted, PipelineDrops, StorageFailures, FlowEvictions, BackendDrops, Started, Protocols, Retained, Paused, Channel, CorrelationID and VPNSessionID. **BackendDrops=null means unknown**, not measured zero.

### Packet model

A packet summary contains Number, Timestamp, Source, Destination, SrcPort, DstPort, Protocol, Info, FlowID, Length, CaptureLength, LinkType, Interface, Seq, Ack, Flags, Window, Scale, TSval, TSecr, PayloadLength, HeaderLength, TTL, Checksum, Warnings and Analysis. Raw bytes, application payload and full trees are not serialized in the summary. Details are retrieved only when requested.

A Field has Name, Value, Offset, Length and optional Children. Byte offsets are packet-local only when supported. Logical reassembled fields have no invented source offsets.

### Flow model

Flow has ID, Client, Server, Transport, State, StateEvidence, Start, End, Directions[2], Packets, Bytes, Resets, Handshake, HandshakeMissing, WindowNegotiated and Protocols. Direction contains Initial, Next, Ack, Window, Scale, EffectiveWindow, TSRecent, counters and Truncated. **Next is the highest observed segment end, not a claim about actual endpoint RCV.NXT.** Missing scaling remains null when handshake evidence is absent. SYN/SYNACK windows are unscaled.

Stream has Direction, Endpoint, Text, Hex, Confidence, Bytes, Gaps, Overlaps, Truncated and SequenceBase. Gaps and overlaps must be considered before interpreting reconstructed application data.

### Model experiment config

```json
{"Method":3,"Profile":"permissive","Trials":20,"Variant":0,"Execution":"simulation"}
```

Additional packet-fixture fields: Seq, Ack, Window, Scale, TSval, Payload. They are for fixed private-address offline specimens, never arbitrary remote transmission. Method 12 selects from recent matching simulated-profile records. The experiment API still refuses live execution. A separate Linux client-agent command provides a fixed-address, controlled-lab Method 1 probe; it is not a public-target or Direct/VPN bypass test.

Result has ID, Method, Name, Execution, Outcome, Evidence, Profile, Started, Ended, Config, Baseline, Inspector, EndpointModel, Trials, Files, PathContext and optional SelectedStrategy. EndpointModel is a **model**, not an actual server observation. Trial repetition measures deterministic model execution, not a current network success rate.

## VPN routes

Inventory: GET `/vpn/providers`, `/instances`, `/interfaces`, `/routes`, `/status`, `/statistics`, `/profiles`, `/sessions`, `/sessions/{id}`, `/traffic-paths`, `/proxies`, `/health`.

- GET `/vpn/route-lookup?target=<IP>`: Linux-only, literal IPv4/IPv6 destination lookup. Returns the current kernel-selected route interface, source address, gateway, table and metric. It sends no traffic and does not prove that another process or proxy uses the same path. Invalid targets return 400; unsupported platforms return 501; route-tool failures return 503.

- POST `/vpn/profiles/import`: `{Provider,Name,Content,Confirmed:true}`. Content is stored only in a protected local file and never returned.
- POST `/vpn/profiles/remove`: `{ProfileID,Confirmed:true}`.
- POST `/vpn/connect`: `{ProfileID,Confirmed:true}`.
- POST `/vpn/disconnect`: `{InstanceID,Confirmed:true}`. Only sessions started by the current manager are controllable; external processes are never killed.
- POST `/vpn/reconnect`: explicit 501 until route restoration and provider-specific reconnect semantics are validated.
- POST `/vpn/capture/start`: `{InnerInterface,OuterInterface,SessionID,Filter,Duration,Confirmed:true}`. Two distinct capture adapters, one correlation ID, no VPN route changes.
- GET `/vpn/capture/status`: independent Inner and Outer counters.
- POST `/vpn/capture/stop`: `{Confirmed:true}`; affects only paired capture pipelines, not VPN connectivity.

Unavailable provider information is not fabricated. See vpn.md for control limitations and recovery.

## SSE model

GET `/events/packets`, `/events/capture`, `/events/flows`, `/events/experiments`, `/events/vpn`.

Each uses `text/event-stream`, an event ID, `event:update`, JSON data, a reconnect delay and a 15-second heartbeat. At most eight client event streams are accepted. Updates are batched at approximately 750 ms. Packet streams send at most 500 summaries per batch, pending-count information and current statistics. They do not send full packet buffers. The browser normally watches capture changes and makes bounded paged queries.

Capture status and FileID distinguish sessions. Packet event IDs are per-session packet numbers; automatic cross-session packet replay is not a durable event log. Events notify the current state rather than claiming persistent replay across process restarts. VPN events expose provider availability/update timestamps, not every peer/route delta; refresh inventory for a fresh detailed snapshot.

## Database

SQLite uses WAL and a busy timeout. `settings` and JSON-metadata `records` store capture/method-experiment metadata. Dedicated non-secret VPN tables are present: vpn_providers, vpn_instances, vpn_profiles, vpn_interfaces, vpn_sessions, vpn_routes, vpn_statistics, vpn_capture_sessions, vpn_experiment_links. Profile/session/capture records are mirrored where used; the remaining tables are reserved for richer persistent monitoring. Packet payloads and secrets remain outside SQLite. This is not a packet-offset index.
