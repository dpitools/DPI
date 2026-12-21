# Execution flow audit

| Workflow | Actual path | Executed evidence / limits |
| --- | --- | --- |
| Startup | main flags -> server.New -> storage.Open/Migrate -> capture/VPN/experiment managers -> method/profile seeds -> routes -> Serve -> frontend session bootstrap | Go/server tests, rebuilt executable browser tests and historical-copy startup PASS. Default service stays on 127.0.0.1. |
| Capture | selected interface -> discovery/limits -> dumpcap stdout -> complete-record PCAP archive -> packet.Decode -> tracker -> retained window/stats -> SSE/API -> stop/wait/close | Controlled loopback browser capture, malformed import preservation, channel isolation and export tests PASS. Every physical/VPN adapter and sustained loss behavior NOT_TESTED. |
| Experiment | strict JSON/config validation -> authoritative method resolution -> compatibility -> exclusive manager run -> method builder/local migration -> shared parsers/model/endpoint -> artifacts -> cancellable transaction -> terminal result | All 57 manager paths PASS. Late cancellation while waiting for SQLite reproduced and fixed. Successful commit is the terminal completion boundary. |
| Cancel | Cancel/request timeout/server shutdown -> run context -> transaction rollback if uncommitted -> bounded independent save of CANCELLED partial result -> manager release | Simulator, protocol and actual local migration persistence tests PASS, repeated 20 times each. Failure to save still returns an error. |
| Reassembly | raw segments and generation identity -> sequence-space ranges -> declared first/last policy -> gap/overlap diagnostics -> protocol consumers | Missing data preceding observed FIN now remains a gap, including empty prefix/wraparound. An observed FIN is not authenticated endpoint acceptance. |
| Restart | existing SQLite + additive schema + metadata seed -> saved experiment/history APIs | Historical DB copy: 17 experiment and 4 capture records byte-equivalent before/after startup; integrity_check=ok. Original archives were not relocated into this DB-only copy. |
| VPN observation | provider/process observations -> interfaces/routes/listeners -> user-assigned capture channels and path context | Discovery and metadata APIs exercised; no actual VPN connect/disconnect or system proxy/route/DNS changes performed. |

Confirmed defects are in BUG_REGISTER.md. Source inspection and a test passing
do not establish all concurrency schedules, OS receive semantics, real DPI
behavior, VPN routing or current censorship effectiveness.
