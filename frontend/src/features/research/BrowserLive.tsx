import { useEffect, useState } from "react";
import { api, saveJSON } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { subscribePolling } from "../../services/polling";
import { Notice } from "../../components/UI";
import { LiveReport, StopLiveButton } from "./LiveSession";
import type { Experiment, Method } from "../../types";
import { MethodChain } from "./MethodChain";
import { ManualBrowserProxy } from "./ManualBrowserProxy";

import { browserDecoySNIError, browserPathSupported, browserTargetError, suggestedDecoySNI, browserMethodName, browserSelectionLabel, type BrowserCapabilities } from "./browserCapabilities";
type Pipeline = { Name: string; State: string; Detail: string; Started: string; Ended: string };
type Progress = { RunID: string; Pipeline: Pipeline[]; Browser: { Browser?: string }; Path: unknown; Plans: unknown };

export function BrowserLive({ onError, onAnalyze }: { onError: (e: unknown) => void; onAnalyze: () => void }) {
  const capabilities = useResource<BrowserCapabilities>("/live/browser/capabilities", [], { Methods: [], Browsers: [] });
  const methods = useResource<Method[]>("/methods", [], []);
  const providers = useResource<{ ID: string; Name: string }[]>("/vpn/providers", [], []);
  const vpnProfiles = useResource<{ ID: string; Name: string; Provider: string }[]>("/vpn/profiles", [], []);
  const [manualBusy, setManualBusy] = useState(false);
  const [method, setMethod] = useState(1), [variant, setVariant] = useState(0);
  const [browser, setBrowser] = useState("firefox"), [mode, setMode] = useState("DIRECT");
  const [target, setTarget] = useState(""), [proxy, setProxy] = useState(""), [provider, setProvider] = useState("");
  const [expectedVPNPeer, setExpectedVPNPeer] = useState("");
  const [decoySNI, setDecoySNI] = useState("example.test");
  const [decoyEdited, setDecoyEdited] = useState(false);
  const [vpnProfile, setVpnProfile] = useState("");
  const [tunnelIface, setTunnelIface] = useState("");
  const [outboundIface, setOutboundIface] = useState("");
  const [dohURL, setDohURL] = useState("auto");
  const [session, setSession] = useState(""), [authorized, setAuthorized] = useState(false), [headless, setHeadless] = useState(false);
  const [busy, setBusy] = useState(false), [result, setResult] = useState<Experiment | null>(null), [progress, setProgress] = useState<Progress | null>(null);
  const selected = capabilities.value.Methods.find(m => m.ID === method);
  const native = methods.value.find(m => m.ID === method);
  useEffect(() => { if (!decoyEdited) setDecoySNI(suggestedDecoySNI(target)); }, [target, decoyEdited]);
  useEffect(() => {
    if (!busy) return;
    return subscribePolling<{ Method: number; BrowserRun?: Progress }>("/experiments/status", value => {
      if (value.Method === method && value.BrowserRun?.Browser?.Browser !== "manual" && value.BrowserRun)
        setProgress(value.BrowserRun);
    });
  }, [method, busy]);
  async function run() {
    setBusy(true); setResult(null); setProgress(null);
    window.dispatchEvent(new Event("medodpi:experiment-starting"));
    try {
      const request = {
        Method: method, Variant: variant, Trials: 1, TimeoutMS: 30000, Execution: "live", Confirmed: authorized, Transport: selected?.BrowserTransport || "tcp",
        Browser: { Browser: browser, ObservationOnly: !!selected?.ObservationOnly, URL: target, Mode: mode, Proxy: mode === "VPN_PROXY" ? proxy : "", Provider: mode === "VPN_PROXY" ? provider : "", VPNSession: mode === "VPN_PROXY" ? session : "", ExpectedVPNPeer: mode === "VPN_PROXY" ? expectedVPNPeer : "", Interface: mode === "DIRECT" ? "any" : mode === "VPN_TUN" ? (tunnelIface || "auto") : "lo", OutboundInterface: mode === "DIRECT" ? outboundIface.trim() : "", DOHURL: dohURL.trim(), DecoySNI: method <= 5 ? decoySNI : "", Authorized: authorized, Headless: headless },
      };
      setResult(await api<Experiment>(mode === "VPN_TUN" ? "/live/browser/vpn-method" : "/experiments/run", "POST", mode === "VPN_TUN" ? { Config: request, ProfileID: vpnProfile, Confirmed: authorized } : request));
    } catch (error) { onError(error); } finally { setBusy(false); }
  }
  const pipeline = busy ? progress?.Pipeline || [] : [];
  const automatic = capabilities.value.Browsers.filter(b => b.ID !== "firefox" && b.Integration === "CHROMIUM_CDP");
  const browserSupported = automatic.some(b => b.ID === browser);
  const variantSupported = selected?.BrowserVariants.includes(variant) ?? false;
  const pathSupported = browserPathSupported(selected, mode);
  const cleartext = selected?.BrowserScheme === "http";
  const targetError = browserTargetError(selected, target);
  const decoyError = method >= 1 && method <= 5 ? browserDecoySNIError(target, decoySNI) : "";
  const targetLabel = cleartext ? "Authorized HTTP test endpoint" : "Authorized HTTPS test endpoint";
  const missing = [
    capabilities.error ? `Cannot load browser capabilities: ${capabilities.error}` : capabilities.busy ? "Loading available browsers and methods." : "",
    !browserSupported && !capabilities.busy ? "Automatic testing needs an installed Chrome or Chromium browser." : "",
    capabilities.value.BrowserLaunchError || "",
    !target ? "Enter the authorized " + (cleartext ? "HTTP" : "HTTPS") + " test endpoint." : "",
    targetError,
    decoyError,
    !pathSupported && !capabilities.busy ? "The selected method requires a different network path. See its adapter limits below." : "",
    !authorized ? "Check the authorization box to enable the test." : "",
    !variantSupported && !capabilities.busy ? "Select a supported browser method and variant." : "",
    mode === "VPN_TUN" && !vpnProfile && !tunnelIface ? "Select a VPN profile or enter an existing VPN tunnel interface. For a first test, choose System route." : "",
    mode === "VPN_PROXY" && (!proxy || !provider) ? "Enter the VPN proxy address and select its provider." : "",
  ].filter(Boolean);
  return <div className="stack">
    <h2>Live browser and VPN testing</h2>
    <div className="controls">
      <label>Browser<select aria-label="Browser" value={browser} disabled={busy || manualBusy} onChange={e => { setBrowser(e.target.value); setAuthorized(false); }}>
        <option value="firefox">Firefox — local proxy</option>
        {automatic.map(b => <option key={b.ID} value={b.ID}>{b.Name} — automatic test</option>)}
      </select></label>
      <span className="micro">{capabilities.value.IPVersion === 4 && "IPv4 only · "}{browser === "firefox" ? "Check the page in Firefox" : "Automatic page-load measurement"}</span>
    </div>
    {browser === "firefox" ? <ManualBrowserProxy capabilities={capabilities} methods={methods} onBusyChange={setManualBusy} onError={onError} onAnalyze={onAnalyze} /> : <>
    <h3 id="automatic-browser-test">Launch a separate browser with automatic telemetry</h3>
    <p>A dedicated Chromium session sends browser traffic through the selected adapter. TCP methods operate on its connection packets, TLS methods transform ClientHello records, and HTTP methods process cleartext requests.</p>
    <fieldset className="stack" disabled={busy}>
    <div className="controls">
      <label>Network path<select aria-label="Network path" value={mode} onChange={e => setMode(e.target.value)}><option value="DIRECT">System route (may use an existing VPN)</option><option value="VPN_TUN">VPN — connect and test through tunnel</option><option value="VPN_PROXY">External VPN local proxy (supported adapters)</option></select></label>
      <label className="check"><input type="checkbox" checked={headless} onChange={e => setHeadless(e.target.checked)} />Headless test browser</label>
    </div>
    {mode === "DIRECT" && <div className="controls">
      <label>Outbound network interface (optional)<select aria-label="Outbound network interface" value={outboundIface} onChange={e => setOutboundIface(e.target.value)}>
        <option value="">System default route</option>
        {(capabilities.value.OutboundInterfaces || []).map(item => <option key={item.Name} value={item.Name}>{item.Name} ({item.IPv4.join(", ")}, MTU {item.MTU})</option>)}
      </select></label>
    </div>}
    <div className="controls">
      <label>IPv4 DNS resolver (use DoH if ISP poisons DNS)<select aria-label="Browser DoH preset" value={dohURL === "auto" || dohURL === "" || (capabilities.value.DOHPresets || []).includes(dohURL) ? dohURL : "__custom__"} onChange={e => { if (e.target.value !== "__custom__") setDohURL(e.target.value); }}>
        <option value="auto">Auto (System IPv4 DNS + DoH fallback on poisoned DNS)</option>
        <option value="">System IPv4 DNS only</option>
        {(capabilities.value.DOHPresets || []).map(preset => <option key={preset} value={preset}>{preset}</option>)}
        {dohURL && dohURL !== "auto" && !(capabilities.value.DOHPresets || []).includes(dohURL) && <option value="__custom__">Custom DoH URL</option>}
      </select></label>
      <label>Custom DoH URL (optional)<input aria-label="Browser DoH URL" type="url" value={dohURL === "auto" ? "" : dohURL} onChange={e => setDohURL(e.target.value)} placeholder="https://1.1.1.1/dns-query" /></label>
    </div>
    {mode === "VPN_PROXY" && <div className="stack">
      <label>VPN provider<select value={provider} onChange={e => setProvider(e.target.value)}><option value="">Select provider</option>{providers.value.map(p => <option key={p.ID} value={p.ID}>{p.Name}</option>)}<option value="external">Other externally managed VPN/proxy</option></select></label>
      <label>Existing local VPN proxy<input aria-label="Existing local VPN proxy" value={proxy} onChange={e => setProxy(e.target.value)} placeholder="socks5://127.0.0.1:PORT or http://127.0.0.1:PORT" /></label>
      <label>Existing VPN session ID, if known<input value={session} onChange={e => setSession(e.target.value)} /></label>
      <label>Expected VPN exit IP (optional)<input aria-label="Expected VPN exit IP" value={expectedVPNPeer} onChange={e => setExpectedVPNPeer(e.target.value)} placeholder="Known public exit IP for your selected VPN" /></label>
      <p className="micro">To verify the exit address, your controlled HTTPS endpoint must echo X-Medo-Run-ID from the __medodpi_run query and X-Medo-Peer-IP from its actual peer socket. A matching receipt verifies that address for this browser request; it does not inspect the encrypted tunnel.</p>
      <Notice>The selected upstream is used without direct fallback. Connecting to a local proxy does not establish VPN egress. Independent endpoint and tunnel evidence are reported separately. Manage or inspect your connection in the existing VPN workspace.</Notice>
    </div>}
    {mode === "VPN_TUN" && <div className="stack">
      <label>Managed VPN profile (optional)<select aria-label="Managed VPN profile" value={vpnProfile} onChange={e => setVpnProfile(e.target.value)}><option value="">Use an already connected VPN</option>{vpnProfiles.value.map(p => <option key={p.ID} value={p.ID}>{p.Name} ({p.Provider})</option>)}</select></label>
      {!vpnProfile && <label>Existing VPN tunnel interface<input aria-label="VPN tunnel interface" value={tunnelIface} onChange={e => setTunnelIface(e.target.value)} placeholder="tun0 or wg0" /></label>}
      <p className="micro">With a managed profile selected, VPN connects first and MedoDPI waits for the destination route to use its tunnel. Otherwise it verifies the existing route and binds the method connection and packet to that tunnel. A provider that has no usable routed tunnel will be reported as unavailable.</p>
    </div>}
    {method >= 1 && method <= 5 && <div className="stack">
      <label>Same-length decoy SNI hostname<input aria-label="Decoy SNI" value={decoySNI} onChange={e => { setDecoyEdited(true); setDecoySNI(e.target.value); }} placeholder="same length as the URL hostname" /></label>
      {decoyError && target && <Notice error>{decoyError}</Notice>}
      <p className="micro">A decoy is a valid DNS hostname—not a URL—with exactly the same character count as the target’s hostname; for example, example.test → xxxxxxx.xxxx. The app suggests one automatically. Methods 1–5 need a real hostname (not an IP), a visible browser SNI, a direct or routed IPv4 TCP connection, and Linux CAP_NET_RAW. They send one validated raw packet before the original browser request; this does not by itself show that a network filter received it.</p>
    </div>}
    <label>{targetLabel}<input aria-label={targetLabel} type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder={(cleartext ? "http" : "https") + "://your-controlled-endpoint.example/test"} /></label>
    <details className="card padded"><summary>Combine methods on one local TCP connection</summary><MethodChain onError={onError} /></details>
    <div className="controls">
      <label>Registered method<select aria-label="Registered method" value={method} onChange={e => { const id = Number(e.target.value); setMethod(id); setVariant(capabilities.value.Methods.find(m => m.ID === id)?.BrowserVariants[0] ?? 0); }}>
        {capabilities.value.Methods.map(m => <option key={m.ID} value={m.ID}>{m.ID}. {browserMethodName(m, m.Name)}{m.BrowserCompatible ? "" : " — missing browser adapter"}</option>)}
      </select></label>
      <label>Method variant<select aria-label="Method variant" value={variant} onChange={e => setVariant(Number(e.target.value))}>{selected?.ObservationOnly ? <option value={0}>0. Observe unchanged HTTPS</option> : native?.Variants?.map((v, i) => <option key={i} value={i} disabled={!selected?.BrowserVariants.includes(i)}>{i}. {v}{selected?.BrowserVariants.includes(i) ? "" : " — unavailable for browser"}</option>)}</select></label>
    </div>
    <b>{browserSelectionLabel({ Method: method, Variant: variant, Mode: mode, Interface: tunnelIface, OutboundInterface: mode === "DIRECT" ? outboundIface.trim() : "", DOH: dohURL.trim(), ObservationOnly: selected?.ObservationOnly })}</b>
    <Notice>{selected?.Limitation || "Loading actual backend capabilities…"}</Notice>
    {selected?.DiagnosticVariants?.includes(variant) && <Notice>This variant is a diagnostic experiment and may prevent the page from loading. Its method result is reported separately from browsing success.</Notice>}
    <label className="check"><input type="checkbox" checked={authorized} onChange={e => setAuthorized(e.target.checked)} />I authorize active testing of this website, including its requested page resources{mode === "VPN_TUN" && vpnProfile ? " and connecting the selected VPN profile" : ""}.</label>
    <p className="micro">Live browser connections use IPv4 only; IPv6 packet analysis remains available for offline captures. A temporary profile uses the selected TCP, TLS, HTTP or QUIC adapter. Each eligible connection uses the selected outbound path. Methods 1–5 require a decoy matching the target hostname’s length and require a real hostname. Packet interception methods also require Linux packet and network administration permissions.</p>
    </fieldset>
    {!busy && missing.length > 0 && <Notice><span>To enable the browser test:</span><ul>{missing.map(reason => <li key={reason}>{reason}</li>)}</ul></Notice>}
    <div className="controls"><button aria-label={mode === "VPN_TUN" ? "VPN — connect and method run" : "LIVE — browser + method + selected path"} disabled={busy || missing.length > 0} onClick={run}>{busy ? "Running…" : mode === "VPN_TUN" ? "VPN — connect and method run" : "LIVE — browser + method + selected path"}</button><StopLiveButton onError={onError} /></div>
    {pipeline.length > 0 && <table><thead><tr><th>Stage</th><th>Backend state</th><th>Started</th><th>Duration</th><th>Evidence</th></tr></thead><tbody>{pipeline.map((s, i) => <tr key={s.Name}><td>{i + 1}. {s.Name}</td><td>{s.State}</td><td>{Date.parse(s.Started) > 0 ? new Date(s.Started).toLocaleTimeString() : "—"}</td><td>{Date.parse(s.Started) > 0 && Date.parse(s.Ended) >= Date.parse(s.Started) ? `${Date.parse(s.Ended) - Date.parse(s.Started)} ms` : "—"}</td><td>{s.Detail}</td></tr>)}</tbody></table>}
    {busy && progress && <details open><summary>Correlated browser events and path evidence</summary><pre className="json-view">{JSON.stringify(progress, null, 2)}</pre></details>}
    {result && <><button onClick={() => saveJSON(`browser-live-${result.ID}.json`, result)}>Export JSON report</button><LiveReport result={result} onAnalyze={onAnalyze} onError={onError} /></>}
    </>}
  </div>;
}
