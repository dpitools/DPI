# Manual Firefox proxy

Updated December 13, 2026. This workflow uses your existing browser. It does not
launch Chromium or require Firefox DevTools integration.

1. Start the rebuilt Linux application as your normal user:
   `./bin/medodpi --open=false --data=./data`.
2. Open `http://127.0.0.1:8787/browser-live`. In **Use your own Firefox through
   the local proxy**, select an outbound path and method, authorize processing,
   then click **Start Firefox proxy**. Capture permissions are required.
3. In Firefox's Network Settings, choose **Manual proxy configuration**. Set
   **HTTP Proxy** to `127.0.0.1`, **Port** to `18080`, and enable **Also use this
   proxy for HTTPS**. Use the displayed port if you changed it. Keep
   `localhost, 127.0.0.1` in **No proxy for** so the app controls stay accessible.
   This listener is an HTTP CONNECT proxy, not a SOCKS proxy.
4. Visit an HTTPS website in Firefox. The page result is your observation;
   encrypted proxy traffic cannot establish a browser page-load event.
5. Click **Stop Firefox proxy** to close the listener and its connections and
   save the report. Change methods and start again. Use a fresh connection and
   avoid cached pages when comparing. Sessions end after five minutes, or if
   capture stops or reaches its packet limit.

TLS record methods **7, 37 (variants 1–3), 38 (variants 0–2), and 39** support
manual HTTPS browsing. **Add another method** builds an ordered chain, up to
16 steps including duplicates. Check compatibility before starting. Each new
eligible connection receives the selected chain. The validator preserves the
ClientHello handshake bytes, checks record boundaries/version rules, and saves
per-step hashes. Unsupported operations fail rather than silently relaying the
connection unchanged. Incomplete/multi-record ClientHellos and SNI-dependent
operations without a visible SNI remain unsupported.

Raw TCP methods **1–5** require an exact HTTPS target, a same-length decoy SNI,
IPv4 and `CAP_NET_RAW`, and only process the selected target in manual mode.
They cannot combine with TLS record methods or run through an HTTP/SOCKS VPN
upstream. This restriction is different from general multi-site TLS browsing.

Additional TCP methods **6, 8–11, 20–22, 35–36, 47–49, 55–57** use
Linux nftables/NFQUEUE interception of application-owned upstream sockets.
They support system routing and routed VPN tunnels. They require
`CAP_NET_ADMIN` and `CAP_NET_RAW` in addition to capture permissions;
the app reports unavailable kernel or permission requirements when starting.
Temporary queue rules match the session's socket mark and are removed at stop.
The method selector lists available variants. Peer-controlled behavior,
truncated captures and unsupported timing experiments remain unavailable.
Methods 48 and 49 require IPv4 and IPv6 respectively. Packet operations can
disrupt a connection; transmission evidence and page loading are separate results.

Receiver methods **14–19 and 23** also support the manual proxy on DIRECT
or a routed VPN_TUN. Enter the exact HTTPS target in the receiver target field;
other destination authorities are rejected. These operations transform genuine
server handshake replies locally after arrival. Local packet delivery and the
receiver's observed outbound resets are reported separately. They do not change
the server packet before an upstream ISP filter sees it. See the
[receiver verification and variants](qa/BROWSER_RECEIVER_ADAPTERS_2026-12-13.md).

TLS methods **40, 51, 52, 53** also operate on the actual browser ClientHello.
Diagnostic variants are identified before starting. Padding or SNI rewrites
change the authenticated handshake transcript and generally prevent a successful
browser handshake; record-preserving variants have different behavior.

HTTP methods **24–28 and 54** require an exact authorized `http://` target
entered in the proxy controls. They transform bodyless GET/HEAD requests on the
system route or VPN tunnel. Method 27 uses an HTTP/2 cleartext upstream and
bridges its response back to the browser. These operations cannot alter an
encrypted HTTPS request. Separate writes do not guarantee TCP segment boundaries.
The current backend capability response supplies method, variant and path
availability to both browser interfaces. DNS methods 29, 30, 43 and 44 are
unchanged.

QUIC methods **31–34, 45, 46**, and method **50's unchanged UDP controls**
use the automatic Chromium test above, with an exact HTTPS hostname supporting
QUICv1/HTTP/3. Chromium maps that origin to the session's loopback UDP relay;
the relay forwards through a direct or tunnel-bound socket. Firefox's HTTP
proxy setting cannot carry QUIC. The first Initial is authenticated, CRYPTO
fragmentation operates on its available frame ranges, and opaque coalesced
packet suffixes are preserved. Peer migration (42), additional browser packet-number
allocation, and malformed UDP headers remain unavailable. The report requires
captured candidate bytes and HTTP/3 relay-path telemetry before classifying the
page as loaded through the QUIC adapter.

## VPN paths and baseline

- **System route:** sockets use the kernel's existing route. A running system
  VPN or transparent proxy may already carry them. This option does not prove
  VPN-free Internet access.
- **VPN local proxy:** browser → MedoDPI → the explicitly configured local
  HTTP/SOCKS5 proxy → its remote destination. No direct fallback. Credentials
  in proxy URLs and self-referential upstreams are rejected.
- **VPN tunnel:** browser → MedoDPI → sockets bound to the selected active TUN
  interface. Each destination route is checked; captures include the loopback
  browser leg. No route or external VPN lifecycle is changed by this workflow.

Run **Baseline: relay traffic unchanged** on the same outbound path before
comparing a method. A site that already loads through the VPN does not show
that the selected method passed Iran's DPI.

These operations change the browser's inner TCP/TLS stream before VPN
encryption. To operate on the VPN's outer connection, use **VPN Manager →
transport test**, supply its server IP/hostname and TCP port, then start the
test before making a new VPN connection. That adapter supports **Method 3
only**, inserting one invalid-TCP-checksum decoy on an observed payload packet;
its control variant only observes and accepts the original. It requires Linux
network administration/raw-socket privileges and is not a general zapret engine.
It does not support UDP VPN transports, WireGuard/QUIC packet manipulation, or
arbitrary method combinations. Keep a VPN upstream from routing back through
the MedoDPI listener.

## Verification scope

Go tests, race checks, frontend tests and 17 Playwright tests passed. Actual
Chromium and dumpcap runs passed 20 TCP/TLS pipeline cases and eight HTTP/3
cases, including temporary owned-socket NFQUEUE rules and cleanup. Real local
HTTP/SOCKS proxy, TLS and HTTP endpoint tests also passed. The released Linux
binary loaded local pages through installed Snap Chromium with methods 39
and 6. See the [full verification report and variant limits](qa/BROWSER_ADAPTER_VERIFICATION_2026-12-12.md).

An actual Firefox page load, public website, external VPN provider lifecycle
and new Iran DPI experiment were not exercised. Verify Firefox behavior on
the operator's machine with its capture permissions. Captures have finite
retention; missing evidence is reported separately from an operation submitted
to a socket.
