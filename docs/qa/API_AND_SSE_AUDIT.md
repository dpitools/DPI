# API and SSE audit

The actual route definitions in server.go, research.go, vpn*.go, tls.go,
export.go and their frontend callers were inspected. Existing route inventories
are retained in docs/API_INVENTORY.md and api_inventory_test.go; no route or JSON
contract was renamed. Parser inventory now includes six existing TCP research
profiles for the three active TCP families.

| Area | Executed evidence | Status / limit |
| --- | --- | --- |
| Authentication / CSRF / Host / Origin | Session/server security tests, invalid-method tests, browser bootstrap | PASS |
| Strict request decoding | Unknown fields, invalid config, duplicate top-level values, bounds | PASS |
| Catalogue/method identity | All 57 stable keys, invalid 0/58, one registry and implementation mapping | PASS |
| Profile discovery / execution | TCP family regression plus real browser selected-profile runs; recognition-family selection | PASS |
| Parser input/history/artifacts | Preserved hashes/bytes, saved comparison lookup, explicit failures | PASS |
| Capture APIs | Valid/invalid import, channel state, selection/export, stale session checks | PASS |
| SSE | Existing cursor/session/reset and shutdown tests; actual browser capture/experiment streams | PASS in tested schedules |
| Slow consumers | Server uses bounded 5-second write deadlines, 8-client ceiling, batched packets and heartbeat | Inspected; exhaustive load/reconnect schedules NOT_TESTED |
| Error paths | Existing server/API inventory tests and cancelled storage regression | PASS in covered cases; every OS/disk failure not certified |

The frontend no longer offers HTTP-stream/IPV6/TCP-research profiles as generic
HTTP/IP/TCP versions. Existing read retry retains channel/abort identity and does
not replay failed mutations. UI/backend result consistency was checked in six
browser workflows, including real disposable endpoint responses. Browser engines
other than the installed Chrome were not tested.
