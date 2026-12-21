# Complete API inventory and executed route checks

Audited 2026-12-04 against actual `internal/server` registration. All routes are under `/api/v1`. Browser static assets are served separately. This inventory describes implementation and tested scope, not a promise that unavailable live laboratory/provider features work.

`internal/server/api_inventory_test.go` exercises every registered GET/POST route with an authenticated valid request or a deliberate safe prerequisite refusal, and anonymous access to every protected route. Public session/health still enforce localhost Host/Origin. Mutations require the token header/CSRF boundary. All five SSE routes emit an initial update and return on cancelled test context. Optional installed TShark filtering/dissection were exercised.

Broad inventory run passed in 11.85 seconds on the Windows audit machine. Protected local profile/synthetic key log storage/removal and failed-upload/session-preservation tests also passed. No real VPN was started/stopped, no host routing/firewall was changed, no ambiguous protocol input was sent to a public server, and no unfiltered capture was started by these route tests. Genuine dedicated loopback capture and full browser behavior are tested separately.

| Method | API | Purpose | Valid request / test setup | Invalid request | Expected result / actual tested scope |
|---|---|---|---|---|---|
| GET | /session | Bootstrap local cookie and token | Same-origin localhost request | Wrong Host/Origin | 200; public only behind host/origin checks |
| GET | /health | Read server health | Localhost GET | Wrong Host/Origin | 200; public health |
| GET | /system/info | Version/platform/backend observations | Authenticated GET | Anonymous / invalid channel | 200; discovery may explicitly503 if unavailable |
| GET | /system/capabilities | Detected platform capability response | Authenticated GET | Anonymous / invalid channel | 200; discovery may explicitly503 if unavailable |
| GET | /system/interfaces | Real capture-interface discovery | Authenticated GET | Anonymous / invalid channel | 200; discovery may explicitly503 if unavailable |
| GET | /capture/status | Selected-channel capture state/counters | GET; primary/inner/outer | channel=typo | 200 /400 |
| GET | /capture/stats | Selected-channel capture state/counters | GET; primary/inner/outer | channel=typo | 200 /400 |
| POST | /capture/start | Start passive selected adapter capture | Capture Config JSON; inventory uses nonexistent interface | Unknown JSON field / malformed limits | Safe400 prerequisite refusal in inventory; actual dedicated loopback capture in browser suite |
| POST | /capture/stop | Stop pipeline or pause/resume display | Authenticated POST against isolated test manager | Anonymous / missing CSRF | 200; capture bytes remain passive |
| POST | /capture/pause | Stop pipeline or pause/resume display | Authenticated POST against isolated test manager | Anonymous / missing CSRF | 200; capture bytes remain passive |
| POST | /capture/resume | Stop pipeline or pause/resume display | Authenticated POST against isolated test manager | Anonymous / missing CSRF | 200; capture bytes remain passive |
| GET | /packets | Retained query/filter/order/pagination | limit=2&offset=1&order=desc | Invalid backend/filter/after/offset/limit/order | 200 /400 |
| GET | /packets/export | Retained selected packet PCAP/PCAPNG | format=pcap&ids=1,2 | Unknown format / evicted explicit ID | 200 binary /400 complete-selection refusal |
| GET | /packets/{id} | Observed packet/details/raw hex compatibility aliases | Existing packet 1 | Nonnumeric / absent packet | 200 JSON Packet/Fields/Hex/CaptureLength;400/404 |
| GET | /packets/{id}/bytes | Observed packet/details/raw hex compatibility aliases | Existing packet 1 | Nonnumeric / absent packet | 200 JSON Packet/Fields/Hex/CaptureLength;400/404 |
| GET | /packets/{id}/details | Observed packet/details/raw hex compatibility aliases | Existing packet 1 | Nonnumeric / absent packet | 200 JSON Packet/Fields/Hex/CaptureLength;400/404 |
| GET | /packets/{id}/dissection | Optional archive TShark JSON | Retained stopped archive frame 1 | Bad frame number / unavailable dependency | 200 installed TShark tested;501 if optional binary absent |
| GET | /flows | Retained directional flow snapshots | Authenticated GET | Anonymous | 200 array |
| GET | /flows/{id} | Inferred shared TCP state | Retained flow ID | Missing flow ID | 200 /404 |
| GET | /flows/{id}/tcp-state | Inferred shared TCP state | Retained flow ID | Missing flow ID | 200 /404 |
| GET | /flows/{id}/packets | All retained packets belonging to flow | Retained flow ID | Missing flow ID | 200 array /404 |
| GET | /flows/{id}/stream | Bounded directional reconstructed stream | policy=first or last | Unknown policy / missing flow | 200 /400/404 |
| GET | /flows/{id}/tls | Shared TLS stream metadata | Retained flow ID | Missing flow ID | 200 array; incomplete/gapped state explicit |
| GET | /files | Capture archive metadata | Authenticated GET | Anonymous | 200 array; private filesystem path redacted |
| POST | /files/open | Upload and transactionally replace loaded capture | Valid PCAP bytes with name=.pcap | Bad extension / malformed bytes | 200;400 preserves prior session and removes rejected upload |
| POST | /files/save | Return already-archived file metadata | Authenticated POST | Anonymous | 200 array; captures archive continuously, no arbitrary destination path |
| GET | /files/{id} | Download stored capture | Registered channel archive ID | Absent ID / wrong channel | 200 binary /404 |
| GET | /methods | Compatibility catalogue endpoint | Authenticated GET | Anonymous | 200: 42 stable entries |
| GET | /methods/{id} | Method descriptor compatibility endpoint | 1,24,42 | 0,43,nonnumeric | 200 /404 |
| GET | /negative-tests | Separate unsupported/conformance claim checks | Authenticated GET | Anonymous | 200 five entries outside catalogue |
| GET | /emulator/profiles | Explicit simplified model profiles | Authenticated GET | Anonymous | 200; no claimed commercial censor equivalence |
| GET | /experiments | Existing result history | Authenticated GET | Anonymous | 200 result array |
| GET | /experiments/{id} | Existing direct result lookup | Saved original or advanced ID | Missing ID | 200 /404 without the 1,000-row lookup cap |
| GET | /experiments/{id}/files/{name} | Compatibility PCAP artifact download | Saved baseline.pcap or experiment.pcap | Unlisted name / unknown run | 200 binary /404 |
| POST | /experiments/plan | Load method/lab planning context | Method24 JSON | Unknown Method0 / invalid JSON | 200 /400; planning is not execution approval |
| POST | /experiments/run | Existing unified cancellable run manager | Original3simulation / advanced25offline; Trials 1 | 42withouttransport / zero trials / unknown profiles / conflictinginput | 200 actual saved observations or explicit 400; no public endpoint |
| POST | /experiments/cancel | Cancel current managed experiment | Authenticated POST | Anonymous | 200; no unrelated processes stopped |
| GET | /laboratory/status | Read narrow laboratory verification | Authenticated request | Anonymous | 200 explicit Available/Verified/Reason; Windows unsupported stays explicit |
| GET | /laboratory/verify | Read narrow laboratory verification | Authenticated request | Anonymous | 200 explicit Available/Verified/Reason; Windows unsupported stays explicit |
| POST | /laboratory/verify | Read narrow laboratory verification | Authenticated request | Anonymous | 200 explicit Available/Verified/Reason; Windows unsupported stays explicit |
| POST | /laboratory/setup | Separate privileged helper instruction | Authenticated request | Anonymous | 501; browser service never elevates or changes host networking |
| POST | /laboratory/cleanup | Separate privileged helper instruction | Authenticated request | Anonymous | 501; browser service never elevates or changes host networking |
| GET | /statistics/protocols | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/conversations | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/endpoints | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/tcp | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/dns | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/tls | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /statistics/traffic | Existing capture-derived statistics view | Authenticated request on loaded fixture | Anonymous | 200; some views are retained-window packets, not complete per-protocol analytics |
| GET | /settings | Read non-secret preferences | Authenticated GET | Anonymous | 200; tls_keylog reference removed |
| POST | /settings | Validated preference update | theme=light refresh=750 reassembly=first | Unknown key / invalid value / trailing JSON | 200 /400 |
| GET | /reports/export | JSON/csv capture/result report | format=json or csv | format=zip | 200 download /400 |
| GET | /vpn/providers | Installed-client capabilities | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/instances | Read-only process/peer evidence | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/interfaces | Native driver/link tunnel evidence | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/routes | IPv4/IPv6 route snapshots | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/status | Combined observations, not connectivity proof | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/proxies | Attributable local/environment proxy observations | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/statistics | Known counters or unavailable values | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/profiles | Nonsecret imported profile metadata | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/sessions | Nonsecret session history | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/traffic-paths | Conservative route/capture inference | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/health | Provider/control/security limitations | Authenticated GET | Anonymous | 200; routes/path503 if native observation fails |
| GET | /vpn/sessions/{id} | Direct saved managed session lookup | Seeded EXITED inventory-session | Missing ID | 200 /404; seed never starts provider |
| POST | /vpn/profiles/import | Protected copied profile storage | Confirmed loopback-only Xray config | Unconfirmed / unsafe profile / malformedJSON | 200 storage-only success tested; original user file untouched |
| POST | /vpn/profiles/remove | Remove inactive imported profile and mirrored metadata | Confirmed generated test profileID | Unconfirmed / active or missing profile | 200 local reference removal;400 refusal |
| POST | /vpn/connect | Explicit managed-provider start boundary | Schema-valid nonexistent profileID | Unconfirmed / missing profile | Inventory: safe 400 refusal; actual provider connection deliberately untested |
| POST | /vpn/disconnect | Explicit managed-provider stop boundary | Schema-valid nonexistent managed sessionID | Unconfirmed / missing session | Inventory: safe 400 refusal; no actual VPN stop |
| POST | /vpn/reconnect | Report unavailable automatic route-recovery flow | Authenticated request | Anonymous | 501; native provider route restoration remains unvalidated |
| GET | /vpn/capture/status | Independent inner/outer capture state | Authenticated GET | Anonymous | 200; adapter assignment not guaranteed |
| POST | /vpn/capture/start | Correlated two-adapter passive start boundary | Confirmed two different discovered interfaces | Same interface / missing confirmation | Inventory: safe 400 refusal; actual simultaneous VPN capture not validated |
| POST | /vpn/capture/stop | Stop owned inner/outer managers | Confirmed POST to isolated idle test managers | Missing confirmation | 200 /400; no VPN lifecycle command |
| GET | /tls/keylog/status | Whether protected supplied key log configured | Authenticated GET | Anonymous | 200; no secret content |
| POST | /tls/keylog | Protected local NSS key log copy | Synthetic valid hex line and X-Medo-Confirm:true | Missing confirmation / malformed line | 200 storage lifecycle tested; no decrypt/transmit |
| POST | /tls/keylog/remove | Remove protected copy and setting | X-Medo-Confirm:true | Missing confirmation | 200 /400 |
| GET | /events/packets | Batched SSE packets updates | Authenticated cancellable stream | Anonymous / wrongverb | 200 initialretry+update; clientcancel closes; root lifecycle tests cover shutdown |
| GET | /events/capture | Batched SSE capture updates | Authenticated cancellable stream | Anonymous / wrongverb | 200 initialretry+update; clientcancel closes; root lifecycle tests cover shutdown |
| GET | /events/flows | Batched SSE flows updates | Authenticated cancellable stream | Anonymous / wrongverb | 200 initialretry+update; clientcancel closes; root lifecycle tests cover shutdown |
| GET | /events/experiments | Batched SSE experiments updates | Authenticated cancellable stream | Anonymous / wrongverb | 200 initialretry+update; clientcancel closes; root lifecycle tests cover shutdown |
| GET | /events/vpn | Batched SSE vpn updates | Authenticated cancellable stream | Anonymous / wrongverb | 200 initialretry+update; clientcancel closes; root lifecycle tests cover shutdown |
| GET | /research/catalogue | Typed 42-entry registry | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/categories | Category counts | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/evidence | Structured source / claim evidence | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/dependencies | Explicit availability and blocked dependencies | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/quic/capability | Real migration dependency capability | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/quic/connections | Retained visible CID / path sightings | Authenticated GET | Anonymous | 200; passive path changes remain unvalidated |
| GET | /research/catalogue/{id} | Typedmethod detail | 24or 42 | 0/43 | 200 /404 |
| GET | /parsers | Named parser profiles | Authenticated GET | Anonymous | 200 identity/version / rules / limits |
| GET | /parsers/{id} | Named profile detail | HTTP.strict | Missing / reserved ID | 200 /404; method collisions separately regression tested |
| POST | /parsers/compare | Store unchanged input and precise parser differences | ProtocolHTTP; Input request Profiles strict / reference | Unknown protocol / profile / base64 / conflicting input | 200 stored comparison;400 invalid configuration |
| GET | /parsers/comparisons | Standalone + experiment comparison history | Authenticated GET | Anonymous | 200 consistent IDs / input artifact metadata required |
| GET | /parsers/comparisons/{id} | Direct comparison lookup | Saved standalone or advanced ID | Missing ID | 200 /404 |
| GET | /parsers/comparisons/{id}/input | Download exact preserved comparisoninput | Saved standalone or advanced ID | Missing ID | 200 bytes; listed history inputs must resolve |
| GET | /experiments/compatibility | Selected mode dependency resolution | method=24&mode=offline | Missing method / unsupported mode for 42 | 200 availability object or400 malformedrequest; false means unavailable |
| POST | /experiments/validate | Validate run config without execution | Method24 Trials 1 Executionoffline | Unknown fields / invalid bounds | 200 compatibility /400 |
| GET | /experiments/status | Managed stage / trial state | Authenticated GET | Anonymous | 200 actual manager state |
| GET | /experiments/runs | Additive run history alias | Authenticated GET | Anonymous | 200 result array |
| GET | /experiments/runs/{id} | Additive direct result alias | Advanced run ID | Missing ID | 200 /404 |
| GET | /experiments/runs/{id}/artifacts | Saved artifact metadata / hashes | Advanced run ID | Missing ID | 200 artifact array /404 |
| GET | /experiments/runs/{id}/artifacts/{name} | Allowlisted run artifactdownload | input.bin in saved result | Unlisted name / path traversal | 200 bytes /404 |
| GET | /flows/{id}/protocol-analysis | Shared parser analysis of reconstructed stream | Retained flow?protocol=HTTP | Missing flow / protocol / gapped stream | 200 or explicit 400/404/409 |
| GET | /packets/{id}/protocol-analysis | Shared parser analysis of captured payload | Packet4?protocol=HTTP | Missing/nonnumeric packet / unknown protocol | 200 or explicit 400/404 |

Inventory contains 102 concrete registered route patterns (aliases and loop-generated routes expanded). HTTP GET patterns also accept HEAD through Go ServeMux; HEAD is not treated as an additional implementation.

## Additional contract/error regressions

- `TestAPIInvalidInputsAndMethodDispatch` covers malformed pagination/filter/channel/backend/JSON, unknownIDs, conflictinginput/profiles and unimplemented42execution. Known routes with wrong HTTP verb must return405 with Allow; unknown routes return404. Literal action paths must not be mistaken for wildcardresource IDs.
- `TestAPIComparisonHistoryHasConsistentIdentityAndOriginalInput` requires both standalone and experiment comparison rows to contain stable ID / artifact hash and downloadable unchanged input.
- `TestAPIFailedExperimentStorageDoesNotOrphanArtifacts` injects SQLite failure for original 3 and advanced 24. Failed unrecorded runs must leave neither result records nor orphaned artifact directories.
- `TestAPIProtectedLocalProfileAndKeyLogLifecycle` imports/removes a harmless protected profile and synthetic key log, verifies redaction and mirror deletion. It never connects the profile or decrypts traffic.
- `TestAPIFailedUploadKeepsLoadedCaptureAndRemovesRejectedFile` preserves prior FileID / packet data after malformed upload and checks no rejected capture file remains.

## Reproduced defects passed to the root repair agent

The initial regression run reproduced a GET `/parsers/compare` wildcard collision (404 parser not found instead of405) and orphaned experimentdirectories after forced SQLite failure in original 3 and advanced 24. Root owns those implementation repairs; these tests remain explicit until rerun after repair. Inconsistent standalone / advanced comparison envelopes were also found and repaired during the review; their regression now passes. Final full-suite status belongs to the final QA reports.

## Response and feature limitations

Capture save returns metadata for continuously archived captures; it does not accept an arbitrary output path. `/packets/{id}/bytes` remains a compatible JSON detail / Hex alias, not a raw byte HTTP body. Some statistics routes return retained packet windows rather than complete DNS / TLS timing analytics. Those existing contracts remain documented rather than silently advertised as richer analysis. Inventory safe refusals do not establish real VPN lifecycle, two-adapter capture or native Linux lab behavior.
