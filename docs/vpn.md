# VPN integration and traffic-path design

The mandatory VPN specification is part of the same application, not a separate service or a new VPN protocol.

Adapters exist for WireGuard, OpenVPN, Xray, V2Fly/V2Ray, sing-box and external v2rayN discovery. The manager uses allowlisted executable names/paths and argument arrays; browser input is never passed to a shell. Supported core profiles run as explicit MedoDPI-managed processes. WireGuard uses native lifecycle commands and may require permissions the unprivileged web service does not have. No automatic elevation occurs.

A process observation is not a connection claim. WireGuard peer endpoints/handshakes/transfer counters are queried only through non-private-key subcommands where available. Interface type is established from native link/driver evidence where possible. Unknown ownership stays unknown. Attributable loopback listeners do not become SOCKS/HTTP merely because of a port number.

Profiles are imported copies. The original remains unchanged. The database stores non-secret metadata and a file reference. Windows uses a protected native DACL for the process identity and local SYSTEM; Linux uses 0700 directories and 0600 files. Missing secure storage causes refusal, not an insecure fallback. There is no OS-keychain integration yet. Imported WireGuard shell hooks and OpenVPN command/plugin hooks are rejected. Non-TUN JSON inbounds must explicitly bind to loopback.

Connect/disconnect/profile changes require a browser confirmation plus authenticated CSRF-protected requests. Existing externally managed VPN sessions are never terminated. A managed core receives a graceful signal; delivery does not prove route restoration. Windows console/process-group and provider signal handling still require actual client tests. Automatic reconnect returns an explicit unsupported response instead of guessing that routes recovered. If control is unavailable, use the native client to stop the connection and inspect system routes/DNS before reconnecting.

The manager does not silently tear down a VPN on browser closure. Browser closure also does not stop the local backend. On backend restart, a previously launched core can be observed as an external process; stale PIDs are not automatically killed or treated as an authenticated controller.

## Two capture layers

The `inner` and `outer` channels are independent passive Go capture managers. A paired start gives them a shared correlation ID and start context, stores non-secret metadata in `vpn_capture_sessions`, and keeps separate packet archives. The UI requires two different selected adapters and confirmation. This is time/session correlation, **not** cryptographic packet-content correlation or proof that an interface was correctly assigned. Ordinary primary capture is separate.

An inner TUN capture can expose application IP/TCP/TLS metadata before encapsulation. An outer physical capture contains the encrypted VPN transport. A proxy path may only be used by some applications. Route snapshots and known peer endpoints are supporting evidence; when they do not determine a path, the result stays VPN_UNKNOWN. Full split-tunnel and per-application path attribution remain open work.

## Linux outer VPN TCP Method 3

The VPN Manager's **transport test** can apply Method 3 to one outbound IPv4 TCP data packet addressed to a configured public VPN-server IP and port. It queues only that exact destination tuple, sends one copy with the TCP checksum changed, then accepts the original packet. The valid-checksum control observes the same first data packet and accepts it without sending a copy. This tests the client-side packet operation against an Outline/V2Ray/Xray TCP transport; it does not prove that a DPI received or filtered the packet, or that the VPN/YouTube connection succeeded because of the method. UDP transports, DNS discovery after start, and Method 3's invalid IPv4-checksum variant are unsupported.

Linux requires `CAP_NET_ADMIN` and `CAP_NET_RAW`, plus NFQUEUE and nftables kernel support. The UI service must run as an ordinary user; grant capabilities only to the MedoDPI executable when you choose to enable this feature:

```bash
sudo setcap cap_net_admin,cap_net_raw+ep ./bin/medodpi
getcap ./bin/medodpi
```

The test installs a temporary in-process nftables rule for the selected IPv4 server and TCP port. It automatically removes that rule after the first matching data packet or after five minutes. Start the test immediately before starting/retrying the VPN client. A valid-checksum control run is available for comparison. The service does not start, stop, or reconfigure Outline/V2Ray. Remove executable capabilities after testing with `sudo setcap -r ./bin/medodpi` if you no longer need this feature. Browser and other child processes do not receive ambient capabilities.

Offline fixture experiments record that they did not traverse a real network path. Merely having a VPN process installed/running does not make a simulated result a VPN measurement.

## Android companion (not implemented)

A future paired companion may report consented VPN-service state, interface metadata, transport, counters and capture metadata over an authenticated local pairing channel. It must require Android user consent and must not expose unrestricted transmission or claim the desktop controls Android's VPN interface. No Android agent is included in this release.
