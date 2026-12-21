# Installed VPN provider support

Existing adapter semantics and limitations are maintained in [vpn.md](../vpn.md). Providers include WireGuard, OpenVPN, Xray, V2Fly/V2Ray, sing-box and v2rayN process discovery. v2rayN external control and Android companion behavior remain unsupported unless an actual documented adapter is available.

The audit uses fake subprocesses to verify managed lifecycle reservations, fast exits and stopping-profile protection. Those tests are not real tunnel/provider integration evidence. No user VPN connect/disconnect/reconfiguration has been performed by this audit. Actual provider/OS permission, route restoration, DNS, interruption and reconnect tests remain separately unvalidated.

Private keys and credential-bearing process output stay out of SQLite/API/logs. Imported copies use protected local files; the original user profile is retained. Mutations require explicit confirmation and only MedoDPI-managed sessions can be stopped.
