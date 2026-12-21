import { useRef, useState } from "react";
import {
  Shield,
  RefreshCw,
  Upload,
  Plug,
  Unplug,
  Route,
  Network,
  CheckCircle2,
  MinusCircle,
  Trash2,
  Search,
} from "lucide-react";
import { api } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Badge, Busy, Empty, Notice, bytes, date } from "../../components/UI";
export function VPNManager({
  onError,
  onCapture,
}: {
  onError: (e: unknown) => void;
  onCapture: (channel: string) => void;
}) {
  const [tab, setTab] = useState("inventory"),
    [busy, setBusy] = useState(false),
    [provider, setProvider] = useState("wireguard"),
    [name, setName] = useState(""),
    [routeTarget, setRouteTarget] = useState("1.1.1.1"),
    [routeLookup, setRouteLookup] = useState<any>(null),
    [routeLookupError, setRouteLookupError] = useState(""),
    [routeLookupBusy, setRouteLookupBusy] = useState(false),
    file = useRef<HTMLInputElement>(null);
  const [transportTarget, setTransportTarget] = useState(""),
    [transportDecoy, setTransportDecoy] = useState("example.com"),
    [transportPort, setTransportPort] = useState("443"),
    [transportVariant, setTransportVariant] = useState("0"),
    [transportStatus, setTransportStatus] = useState<any>(null),
    [transportBusy, setTransportBusy] = useState(false);
  const proxies = useResource<any[]>("/vpn/proxies", [], []);
  const r = useResource<any>("/vpn/status", [], {
      Providers: [],
      Instances: [],
      Interfaces: [],
      Routes: [],
    }),
    profiles = useResource<any[]>("/vpn/profiles", [], []),
    sessions = useResource<any[]>("/vpn/sessions", [], []);
  async function act(path: string, value: any) {
    setBusy(true);
    try {
      await api("/vpn/" + path, "POST", { ...value, Confirmed: true });
      r.refresh();
      profiles.refresh();
      sessions.refresh();
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  async function importFile(f: File) {
    if (!name.trim()) {
      onError(Error("Give the imported profile a name first."));
      return;
    }
    if (
      !window.confirm(
        "Import this profile into protected local storage? Credentials stay in a restricted file, not the database. No VPN will be started.",
      )
    )
      return;
    setBusy(true);
    try {
      await api("/vpn/profiles/import", "POST", {
        Provider: provider,
        Name: name,
        Content: await f.text(),
        Confirmed: true,
      });
      profiles.refresh();
      setName("");
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  async function lookupDestinationRoute() {
    setRouteLookupError("");
    setRouteLookup(null);
    setRouteLookupBusy(true);
    try {
      setRouteLookup(
        await api<any>(
          "/vpn/route-lookup?target=" + encodeURIComponent(routeTarget.trim()),
        ),
      );
    } catch (e) {
      setRouteLookupError(e instanceof Error ? e.message : String(e));
    } finally {
      setRouteLookupBusy(false);
    }
  }
  return (
    <div className="stack">
      <div className="card vpn-hero">
        <div className="hero-icon">
          <Shield size={29} />
        </div>
        <div>
          <h2>VPN Manager</h2>
          <p>Installed clients. Observed routes. One evidence trail.</p>
        </div>
        <button
          onClick={() => {
            r.refresh();
            sessions.refresh();
          }}
        >
          {r.busy ? <Busy /> : <RefreshCw size={15} />}Refresh observations
        </button>
      </div>
      <Notice>
        Discovery is read-only. Process presence does not prove a tunnel is
        connected. Inner traffic and encrypted outer transport are analyzed
        separately; uncertain paths remain UNKNOWN.
      </Notice>
      {[r.error, profiles.error, sessions.error, proxies.error].filter(Boolean).map((e, i) => <Notice error key={i}>{e}</Notice>)}
      <div className="tabs">
        {["inventory", "interfaces", "routes", "proxies", "sessions", "transport test"].map(
          (t) => (
            <button
              key={t}
              className={tab === t ? "active" : ""}
              onClick={() => setTab(t)}
            >
              {t}
            </button>
          ),
        )}
      </div>
      {tab === "inventory" && (
        <>
          <div className="provider-grid">
            {r.value.Providers.map((p: any) => (
              <div className="card provider" key={p.ID}>
                <div className="provider-name">
                  <Shield size={20} />
                  <h3>{p.Name}</h3>
                  {p.Installed ? (
                    <CheckCircle2 className="teal" size={17} />
                  ) : (
                    <MinusCircle className="subtle" size={17} />
                  )}
                </div>
                <Badge tone={p.Installed ? "green" : "muted"}>
                  {p.Installed ? "INSTALLED" : "NOT FOUND"}
                </Badge>
                <p>{p.Mode}</p>
                <small>{p.Note}</small>
              </div>
            ))}
          </div>
          <div className="card">
            <div className="section-heading">
              <h3>Observed client processes & peers</h3>
              <Badge>{r.value.Instances.length} observations</Badge>
            </div>
            {r.value.Instances.length ? (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>PROVIDER</th>
                      <th>STATE / EVIDENCE</th>
                      <th>INTERFACE / ENDPOINT</th>
                      <th>TRANSFER</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {r.value.Instances.map((i: any) => (
                      <tr key={i.ID}>
                        <td>
                          {i.Provider}
                          <small>PID {i.PID || "not available"}</small>
                        </td>
                        <td>
                          <Badge>{i.State}</Badge>
                          <small>{i.Evidence}</small>
                        </td>
                        <td>
                          {i.Interface || "unknown"}
                          <small>{i.Endpoint || "endpoint not exposed"}</small>
                        </td>
                        <td>
                          ? {i.Uploaded == null ? "unknown" : bytes(i.Uploaded)}
                          <br />? {i.Downloaded == null ? "unknown" : bytes(i.Downloaded)}
                        </td>
                        <td>
                          {i.Managed && (
                            <button
                              disabled={busy}
                              onClick={() => {
                                if (
                                  window.confirm(
                                    "Disconnect this MedoDPI-managed VPN session? Network routes and connectivity may change.",
                                  )
                                )
                                  act("disconnect", { InstanceID: i.ID });
                              }}
                            >
                              <Unplug size={14} />
                              Disconnect
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <Empty
                title="No supported client process observed"
                text="A missing provider does not affect packet analysis. No network configuration has been changed."
              />
            )}
          </div>
          <div className="card padded">
            <h3>Protected configuration references</h3>
            <p className="subtle">
              Profiles remain separate from laboratory configurations. The
              original file is preserved. Private keys are never returned to the
              browser or stored in SQLite.
            </p>
            <div className="controls import-controls">
              <select
                value={provider}
                onChange={(e) => setProvider(e.target.value)}
              >
                <option value="wireguard">WireGuard .conf</option>
                <option value="openvpn">OpenVPN .ovpn</option>
                <option value="xray">Xray JSON</option>
                <option value="v2ray">V2Ray JSON</option>
                <option value="singbox">sing-box JSON</option>
              </select>
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Profile name"
                maxLength={80}
              />
              <button disabled={busy} onClick={() => file.current?.click()}>
                <Upload size={14} />
                Import profile
              </button>
              <input
                hidden
                ref={file}
                type="file"
                accept=".conf,.ovpn,.json"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) importFile(f);
                  e.target.value = "";
                }}
              />
            </div>
            {profiles.value.length > 0 && (
              <table>
                <thead>
                  <tr>
                    <th>PROFILE</th>
                    <th>PROVIDER</th>
                    <th>MODE</th>
                    <th>CONTROLS</th>
                  </tr>
                </thead>
                <tbody>
                  {profiles.value.map((p) => (
                    <tr key={p.ID}>
                      <td>{p.Name}</td>
                      <td>{p.Provider}</td>
                      <td>{p.Mode}</td>
                      <td>
                        <div className="controls">
                          <button
                            disabled={
                              busy ||
                              !r.value.Providers.find(
                                (v: any) => v.ID === p.Provider,
                              )?.CanConnect
                            }
                            onClick={() => {
                              if (
                                window.confirm(
                                  "Start " +
                                    p.Name +
                                    " using the installed " +
                                    p.Provider +
                                    " client? This may change network routes and DNS. Your existing profiles will not be overwritten.",
                                )
                              )
                                act("connect", { ProfileID: p.ID });
                            }}
                          >
                            <Plug size={14} />
                            Connect
                          </button>
                          <button
                            className="icon"
                            title="Remove imported profile"
                            disabled={busy}
                            onClick={() => {
                              if (
                                window.confirm(
                                  "Remove this imported profile reference and its protected local copy? The original is preserved.",
                                )
                              )
                                act("profiles/remove", { ProfileID: p.ID });
                            }}
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <Notice>
              No OS keychain integration yet. Imports use restricted local files
              (Windows ACL / Linux 0600). Provider permissions and validated
              lifecycle support vary; failures are shown explicitly.
            </Notice>
          </div>
        </>
      )}
      {tab === "transport test" && (
        <div className="card padded stack">
          <h3>Test the VPN server TCP transport</h3>
          <Notice>
            Start this test before a new VPN TCP connection. It observes packets to the selected public VPN server and TCP port. Method 3 inserts one decoy ClientHello with a bad TCP checksum using the observed connection fields, then accepts the original packet. This applies to the VPN's outer TCP connection. UDP transports and IP checksum corruption are unsupported.
          </Notice>
          <label>VPN server hostname or public IPv4<input value={transportTarget} onChange={e => setTransportTarget(e.target.value.trim())} placeholder="VPN server hostname or IP" /></label>
          <label>VPN server TCP port<input type="number" min={1} max={65535} value={transportPort} onChange={e => setTransportPort(e.target.value)} /></label>
          <label>Method 3 mode<select value={transportVariant} onChange={e => setTransportVariant(e.target.value)}><option value="0">Corrupted TCP checksum</option><option value="1">Valid checksum control</option></select></label>
          {transportVariant === "0" && <label>Outer transport decoy SNI<input aria-label="Outer transport decoy SNI" value={transportDecoy} onChange={e => setTransportDecoy(e.target.value.trim())} /></label>}
          <div className="controls">
            <button disabled={transportBusy || !transportTarget || !transportPort} onClick={async () => {
              if (!window.confirm("Install a temporary narrowly scoped NFQUEUE rule for this VPN server TCP port? It is removed on stop or after five minutes. Start the VPN client immediately after starting this test.")) return;
              setTransportBusy(true);
              try {
                setTransportStatus(await api<any>("/vpn/transport/start", "POST", {Method: 3, Variant: Number(transportVariant), Target: transportTarget, DecoySNI: transportDecoy, Port: Number(transportPort), DurationSeconds: 300, Confirmed: true}));
              } catch (e) { onError(e); }
              finally { setTransportBusy(false); }
            }}>{transportBusy ? <Busy /> : <Plug size={14} />}Start outer method test</button>
            <button disabled={transportBusy || !transportStatus?.ID || Date.parse(transportStatus.Ended) > 0} onClick={async () => {
              if (!window.confirm("Stop the temporary VPN transport test and remove its exact nftables rule?")) return;
              setTransportBusy(true);
              try { setTransportStatus(await api<any>("/vpn/transport/stop", "POST", {Confirmed: true})); }
              catch (e) { onError(e); }
              finally { setTransportBusy(false); }
            }}><Unplug size={14} />Stop transport test</button>
            <button disabled={transportBusy} onClick={async () => {
              try { setTransportStatus(await api<any>("/vpn/transport/status")); }
              catch (e) { onError(e); }
            }}>Refresh status</button>
          </div>
          {transportStatus && <div className="stack" role="status">
            <b>{transportStatus.State}</b>
            <p>Target: {transportStatus.Target} → {transportStatus.ResolvedIP}:{transportStatus.Port}; method {transportStatus.Method}/{transportStatus.Variant}; interface {transportStatus.Interface || "not observed"}; queue {transportStatus.Queue || "starting"}</p>
            <p>Observed target packets: {transportStatus.PacketsSeen}; candidate copies transmitted: {transportStatus.CandidatesTransmitted}</p>
            {transportStatus.Error && <Notice error>{transportStatus.Error}</Notice>}
            <Notice>{transportStatus.Evidence || "Status is local to this app run."}</Notice>
          </div>}
          <p className="micro">Requires Linux CAP_NET_ADMIN, CAP_NET_RAW, nftables, and an IPv4 TCP VPN endpoint. The temporary rule filters the selected remote IP and port; unrelated destination traffic bypasses the queue. Compare this run with the valid checksum control.</p>
        </div>
      )}
      {tab === "interfaces" && (
        <div className="stack">
          <PairedCapture onError={onError} />
          <div className="card">
            <div className="section-heading">
              <h3>Interface observations</h3>
              <div className="controls">
                <button onClick={() => onCapture("inner")}>
                  Inspect inner channel
                </button>
                <button onClick={() => onCapture("outer")}>
                  Inspect outer channel
                </button>
              </div>
            </div>
            <Notice>
              Channels are user-assigned observation points, not proof of
              routing. Select the actual tunnel and physical adapters. Correlate
              by capture time and VPN session; outer payload remains encrypted.
            </Notice>
            <table>
              <thead>
                <tr>
                  <th>INTERFACE</th>
                  <th>TYPE / EVIDENCE</th>
                  <th>ADDRESSES</th>
                  <th>MTU</th>
                  <th>STATE</th>
                </tr>
              </thead>
              <tbody>
                {r.value.Interfaces.map((i: any) => (
                  <tr key={i.Index}>
                    <td>{i.Name}</td>
                    <td>
                      {i.Type}
                      <small>{i.TypeEvidence}</small>
                    </td>
                    <td className="mono">{i.Addresses.join(", ")}</td>
                    <td>{i.MTU}</td>
                    <td>{i.State}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {tab === "routes" && (
        <div className="card">
          <div className="section-heading">
            <h3>Routing table snapshot</h3>
            <Badge>OBSERVED</Badge>
          </div>
          <Notice>
            A route snapshot can support an inference; policy routing,
            per-application proxies and split tunnels require additional
            evidence. No route is modified here.
          </Notice>
          {r.value.RouteError && <Notice error>{r.value.RouteError}</Notice>}
          <div className="card padded stack">
            <h3>Look up a destination route</h3>
            <Notice>
              Enter an IPv4 or IPv6 address. On Linux this asks iproute2 which
              route the kernel selects for MedoDPI at this moment. It sends no
              traffic and changes no routes; a browser proxy or another
              application may use a different path.
            </Notice>
            <form
              className="controls"
              onSubmit={(event) => {
                event.preventDefault();
                void lookupDestinationRoute();
              }}
            >
              <input
                aria-label="Destination IP address"
                autoComplete="off"
                maxLength={64}
                placeholder="1.1.1.1 or 2606:4700:4700::1111"
                value={routeTarget}
                onChange={(event) => setRouteTarget(event.target.value)}
              />
              <button disabled={routeLookupBusy || !routeTarget.trim()}>
                {routeLookupBusy ? <Busy /> : <Search size={14} />}
                Look up route
              </button>
            </form>
            {routeLookupError && <Notice error>{routeLookupError}</Notice>}
            {routeLookup && (
              <div className="stack">
                <div className="three-col">
                  <div className="metric-mini">
                    <span>DESTINATION / TYPE</span>
                    <b className="mono">
                      {routeLookup.Target} / {routeLookup.Type || "unknown"}
                    </b>
                  </div>
                  <div className="metric-mini">
                    <span>INTERFACE / SOURCE</span>
                    <b>
                      {routeLookup.Interface || "not reported"} /{" "}
                      {routeLookup.Source || "not reported"}
                    </b>
                  </div>
                  <div className="metric-mini">
                    <span>GATEWAY / TABLE / METRIC</span>
                    <b>
                      {routeLookup.Gateway || "on-link"} /{" "}
                      {routeLookup.Table || "default"} / {routeLookup.Metric}
                    </b>
                  </div>
                </div>
                <p className="micro">{routeLookup.Evidence}</p>
              </div>
            )}
          </div>
          <div className="table-wrap route-table">
            <table>
              <thead>
                <tr>
                  <th>DESTINATION</th>
                  <th>NEXT HOP</th>
                  <th>INTERFACE</th>
                  <th>METRIC</th>
                </tr>
              </thead>
              <tbody>
                {r.value.Routes.map((v: any, i: number) => (
                  <tr key={i}>
                    <td className="mono">{v.Destination}</td>
                    <td className="mono">{v.Gateway}</td>
                    <td>{v.Interface}</td>
                    <td>{v.Metric}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {tab === "proxies" && (
        <div className="card">
          <div className="section-heading">
            <h3>Observed loopback proxy listeners</h3>
            <button onClick={proxies.refresh}>Refresh</button>
          </div>
          <Notice>
            These sockets belong to observed cores. No SOCKS/HTTP protocol or
            system-wide routing is assumed from a port number. Applications can
            bypass a configured proxy.
          </Notice>
          {proxies.value.length ? (
            <table>
              <thead>
                <tr>
                  <th>ENDPOINT</th>
                  <th>PROVIDER</th>
                  <th>PROTOCOL</th>
                  <th>EVIDENCE</th>
                </tr>
              </thead>
              <tbody>
                {proxies.value.map((p: any, i: number) => (
                  <tr key={i}>
                    <td>{p.Endpoint}</td>
                    <td>{p.Provider}</td>
                    <td>{p.Protocol}</td>
                    <td>{p.Evidence}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <Empty
              title="No attributable loopback proxy listeners"
              text="This does not prove that no proxy is configured. Unsupported or unobserved paths remain unknown."
            />
          )}
        </div>
      )}
      {tab === "sessions" && (
        <div className="card">
          <div className="section-heading">
            <h3>Managed session history</h3>
          </div>
          {sessions.value.length ? (
            <table>
              <thead>
                <tr>
                  <th>PROVIDER</th>
                  <th>STARTED</th>
                  <th>STATE</th>
                  <th>ERROR</th>
                </tr>
              </thead>
              <tbody>
                {sessions.value.map((s) => (
                  <tr key={s.ID}>
                    <td>{s.Provider}</td>
                    <td>{date(s.Started)}</td>
                    <td>{s.State}</td>
                    <td>{s.Error}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <Empty
              title="No managed VPN sessions"
              text="MedoDPI has not connected or disconnected a VPN."
            />
          )}
        </div>
      )}
    </div>
  );
}

function PairedCapture({ onError }: { onError: (e: unknown) => void }) {
  const interfaces = useResource<any[]>("/system/interfaces", [], []),
    status = useResource<any>("/vpn/capture/status", [], null);
  const [inner, setInner] = useState(""),
    [outer, setOuter] = useState(""),
    [busy, setBusy] = useState(false);
  async function run(action: string) {
    if (
      !window.confirm(
        action === "start"
          ? "Start two passive captures on the selected tunnel and physical adapters? Sensitive traffic stays local. This does not change VPN connectivity."
          : "Stop the paired passive captures? The VPN connection itself will not be changed.",
      )
    )
      return;
    setBusy(true);
    try {
      await api(
        "/vpn/capture/" + action,
        "POST",
        action === "start"
          ? {
              InnerInterface: inner,
              OuterInterface: outer,
              Duration: 0,
              Confirmed: true,
            }
          : { Confirmed: true },
      );
      status.refresh();
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="card padded">
      <h3>Correlated inner / outer capture</h3>
      <p>
        Two independent Go capture pipelines share a correlation ID and
        timestamps. Ciphertext is never presented as inner application data.
      </p>
      <div className="two-col">
        <label>
          Inner tunnel interface
          <select value={inner} onChange={(e) => setInner(e.target.value)}>
            <option value="">Select verified tunnel adapter</option>
            {interfaces.value.map((i) => (
              <option key={i.ID} value={i.ID}>
                {i.Name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Outer physical interface
          <select value={outer} onChange={(e) => setOuter(e.target.value)}>
            <option value="">Select physical adapter</option>
            {interfaces.value.map((i) => (
              <option key={i.ID} value={i.ID}>
                {i.Name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <div className="controls" style={{ marginTop: 18 }}>
        <button
          className="primary"
          disabled={busy || !inner || !outer || inner === outer}
          onClick={() => run("start")}
        >
          Start paired passive capture
        </button>
        <button disabled={busy} onClick={() => run("stop")}>
          Stop paired capture
        </button>
        <button onClick={status.refresh}>Refresh counters</button>
      </div>
      {status.value && (
        <p className="micro" style={{ marginTop: 13 }}>
          Inner: {status.value.Inner.State} ? {status.value.Inner.Packets}{" "}
          packets / Outer: {status.value.Outer.State} ?{" "}
          {status.value.Outer.Packets} packets
        </p>
      )}
    </div>
  );
}
