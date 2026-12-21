import { useEffect, useRef, useState } from "react";
import { api, saveJSON } from "../../services/api";
import { Notice } from "../../components/UI";
import { LiveReport } from "./LiveSession";
import type { Experiment, Method } from "../../types";
import { browserDecoySNIError, browserPathSupported, browserTargetError, suggestedDecoySNI, browserMethodName, browserSelectionLabel, type BrowserCapabilities, type BrowserSelection, type BrowserStep as Step } from "./browserCapabilities";

type Resource<T> = { value: T; busy: boolean; error: string };
type Status = { State: string; Selection?: BrowserSelection; Proxy?: string; RunID?: string; Error?: string; Result?: Experiment; Progress?: { Path?: { Connections?: unknown[] }; Errors?: string[] } };
type Check = { ExecutionAvailable: boolean; Status: string; Reasons: string[] };

export function ManualBrowserProxy({ capabilities, methods, onError, onAnalyze, onBusyChange }: {
  capabilities: Resource<BrowserCapabilities>;
  methods: Resource<Method[]>;
  onError: (e: unknown) => void;
  onAnalyze: () => void;
  onBusyChange: (busy: boolean) => void;
}) {
  const [steps, setSteps] = useState<Step[]>([{ Method: 1, Variant: 0 }]);
  const [baseline, setBaseline] = useState(false);
  const [port, setPort] = useState("18080"), [mode, setMode] = useState("DIRECT");
  const [upstream, setUpstream] = useState(""), [iface, setIface] = useState("");
  const [outboundIface, setOutboundIface] = useState(""), [dohURL, setDohURL] = useState("auto");
  const [target, setTarget] = useState(""), [decoy, setDecoy] = useState("");
  const customDecoy = useRef(false);
  const [authorized, setAuthorized] = useState(false), [starting, setStarting] = useState(false), [stopping, setStopping] = useState(false);
  const [error, setError] = useState(""), [pollError, setPollError] = useState("");
  const [checking, setChecking] = useState(false);
  const busy = starting || stopping || checking;
  const statusRevision = useRef(0), pendingStatus = useRef(0);
  const [status, setStatus] = useState<Status>({ State: "IDLE" }), [check, setCheck] = useState<Check | null>(null);
  const running = status.State === "RUNNING" || status.State === "STARTING";
  const active = running || status.State === "STOPPING";
  useEffect(() => onBusyChange(busy || active), [busy, active, onBusyChange]);
  const selected = capabilities.value.Methods.find(m => m.ID === steps[0].Method);
  const observation = !baseline && steps.length === 1 && !!selected?.ObservationOnly;
  const selection: BrowserSelection = {
    Method: baseline || steps.length > 1 ? 37 : steps[0].Method,
    Variant: baseline || steps.length > 1 ? 2 : steps[0].Variant,
    Chain: !baseline && steps.length > 1 ? steps : [],
    Baseline: baseline, Mode: mode, ObservationOnly: observation, Interface: iface.trim(),
    OutboundInterface: mode === "DIRECT" ? outboundIface.trim() : "",
    DOH: dohURL.trim(),
  };
  const displayedPort = active && status.Proxy ? status.Proxy.split(":").at(-1) : port;
  const cleartext = !baseline && steps.length === 1 && selected?.BrowserScheme === "http";
  const receiver = !baseline && steps.length === 1 && ((steps[0].Method >= 14 && steps[0].Method <= 19) || steps[0].Method === 23);
  const targetRequired = !baseline && steps.length === 1 && (selected?.ManualTargetRequired || observation || cleartext || receiver || steps[0].Method <= 5);
  const packetTarget = targetRequired && !observation && !cleartext && !receiver && steps[0].Method > 5;
  const rawTCPSelected = !baseline && steps.some(s => s.Method >= 1 && s.Method <= 5);
  const decoySuggestion = rawTCPSelected ? suggestedDecoySNI(target) : "";
  const decoyError = rawTCPSelected ? browserDecoySNIError(target, decoy) : "";
  useEffect(() => {
    if (!customDecoy.current) setDecoy(decoySuggestion);
  }, [decoySuggestion]);
  const missing = [
    !authorized ? "Check the authorization box beside the proxy controls." : "",
    !/^\d+$/.test(port) || Number(port) < 1024 || Number(port) > 65535 ? "Choose an unused local proxy port from 1024 through 65535." : "",
    mode === "VPN_PROXY" && !upstream.trim() ? "Enter the VPN upstream proxy address." : "",
    mode === "VPN_TUN" && !iface.trim() ? "Enter the existing VPN tunnel interface." : "",
    !baseline && steps.some(s => s.Method <= 5) && mode === "VPN_PROXY" ? "Methods 1–5 require a system route or VPN tunnel. Select a TLS method to use a local VPN proxy." : "",
    rawTCPSelected && !target ? "Enter the exact HTTPS target for the raw TCP method." : "",
    decoyError,
    cleartext && !target ? "Enter the exact authorized HTTP target." : "",
    receiver && !target ? "Enter the exact authorized HTTPS target for the receiver method." : "",
    observation && !target ? "Enter the exact authorized HTTPS target for the observation." : "",
    packetTarget && !target ? "Enter the exact authorized HTTPS target for the packet method." : "",
    targetRequired ? browserTargetError(selected, target) : "",
    !baseline && steps.length === 1 && selected?.ManualCompatible === false && selected.BrowserCompatible ? "This method requires an automatic browser test. Select Chrome or Chromium above." : "",
    !baseline && steps.length === 1 && selected?.BrowserCompatible === false ? "This method has no browser adapter on this server." : "",
    !baseline && steps.length > 1 && !check?.ExecutionAvailable ? "Check the browser chain before starting." : "",
    !baseline && steps.length === 1 && !capabilities.busy && selected?.BrowserCompatible && !browserPathSupported(selected, mode) ? "The selected method is unavailable on this outbound path." : "",
    !baseline && steps.length === 1 && !capabilities.busy && selected?.BrowserCompatible !== false && !selected?.BrowserVariants.includes(steps[0].Variant) ? "Choose an available browser variant." : "",
    !capabilities.busy && capabilities.value.ManualProxy === false ? "The manual Firefox proxy is unavailable on this server (Linux is required). Offline analysis remains available." : "",
    capabilities.busy || methods.busy ? "Loading browser adapters." : "",
    capabilities.error ? `Cannot load browser adapters: ${capabilities.error}` : "",
    methods.error ? `Cannot load methods: ${methods.error}` : "",
  ].filter(Boolean);
  useEffect(() => {
    let disposed = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const controller = new AbortController();
    const refresh = async () => {
      const revision = statusRevision.current;
      try {
        if (pendingStatus.current) return;
        const value = await api<Status>("/live/browser/proxy/status", "GET", undefined, controller.signal);
        if (!disposed && revision === statusRevision.current && !pendingStatus.current) { setStatus(value); setPollError(""); }
      } catch (e) {
        if (!disposed && revision === statusRevision.current && !pendingStatus.current) setPollError(e instanceof Error ? e.message : String(e));
      } finally { if (!disposed) timer = setTimeout(refresh, 2000); }
    };
    void refresh();
    return () => { disposed = true; clearTimeout(timer); controller.abort(); };
  }, []);
  function change(next: Step[]) { setSteps(next); setCheck(null); }
  async function start() {
    if (capabilities.value.ManualProxy === false) return;
    setStarting(true); setError("");
    const revision = ++statusRevision.current;
    pendingStatus.current++;
    try {
      const value = await api<Status>("/live/browser/proxy/start", "POST", {
        Method: selection.Method, Variant: selection.Variant, Chain: selection.Chain,
        Trials: 1, TimeoutMS: 300000, Execution: "live", Confirmed: authorized,
        Browser: { Browser: "manual", Listen: `127.0.0.1:${Number(port)}`, URL: targetRequired ? target : target.trim(), Baseline: baseline, ObservationOnly: observation, Mode: mode,
          Proxy: mode === "VPN_PROXY" ? upstream.trim() : "", Provider: mode === "VPN_PROXY" ? "external" : "",
          Interface: mode === "VPN_PROXY" ? "lo" : mode === "VPN_TUN" ? iface.trim() : "any",
          OutboundInterface: mode === "DIRECT" ? outboundIface.trim() : "",
          DOHURL: dohURL.trim(),
          DecoySNI: rawTCPSelected ? decoy : "", Authorized: authorized },
      });
      if (revision === statusRevision.current) { setStatus(value); setPollError(""); }
    } catch (e) {
      if (revision === statusRevision.current) { setError(e instanceof Error ? e.message : String(e)); }
    } finally { pendingStatus.current--; setStarting(false); }
  }
  const reportErrors = new Set([...(status.Result?.Live?.Errors || []), ...(status.Result?.Live?.MissingRequirements || [])]);
  const errors = new Set([error, pollError, status.Error, ...(status.Progress?.Errors || [])].filter((e): e is string => !!e && !reportErrors.has(e)));
  return <div id="firefox-local-proxy" className="card padded stack">
    <h3>Use your own Firefox through the local proxy</h3>
    <p>Start the proxy, then open a website in Firefox and check whether it loads. For method tests, the proxy processes new connections supported by the selected method. Stop it before changing methods.</p>
    <p className="micro">Live browser connections are IPv4-only. IPv6 destinations and resources are unavailable through this live proxy; IPv6 packet analysis remains available for offline captures.</p>
    {active && status.Selection ? <div className="stack">
      <b>Active session · {browserSelectionLabel(status.Selection)}</b>
      <span className="micro">The server keeps these settings until the proxy stops.</span>
    </div> : <fieldset disabled={busy || active} className="stack" onChange={() => setError("")}>

      <div className="controls">
        <label>Local proxy port<input aria-label="Manual proxy port" type="number" min={1024} max={65535} value={port} onChange={e => setPort(e.target.value)} /></label>
        <label>Outbound path<select aria-label="Manual proxy outbound path" value={mode} onChange={e => setMode(e.target.value)}>
          <option value="DIRECT">System route (includes an existing system VPN)</option>
          <option value="VPN_PROXY">Chain to a VPN's local HTTP/SOCKS5 proxy</option>
          <option value="VPN_TUN">Bind to an existing VPN tunnel</option>
        </select></label>
      </div>
      {mode === "DIRECT" && <div className="controls">
        <label>Outbound network interface (optional, e.g. Wi-Fi wlp8s0)<select aria-label="Manual outbound network interface" value={outboundIface} onChange={e => setOutboundIface(e.target.value)}>
          <option value="">System default route</option>
          {(capabilities.value.OutboundInterfaces || []).map(item => <option key={item.Name} value={item.Name}>{item.Name} ({item.IPv4.join(", ")}, MTU {item.MTU})</option>)}
        </select></label>
      </div>}
      <div className="controls">
        <label>IPv4 DNS resolver (use DoH if ISP poisons DNS)<select aria-label="Manual DoH preset" value={dohURL === "auto" || dohURL === "" || (capabilities.value.DOHPresets || []).includes(dohURL) ? dohURL : "__custom__"} onChange={e => { if (e.target.value !== "__custom__") setDohURL(e.target.value); }}>
          <option value="auto">Auto (System IPv4 DNS + DoH fallback on poisoned DNS)</option>
          <option value="">System IPv4 DNS only</option>
          {(capabilities.value.DOHPresets || []).map(preset => <option key={preset} value={preset}>{preset}</option>)}
          {dohURL && dohURL !== "auto" && !(capabilities.value.DOHPresets || []).includes(dohURL) && <option value="__custom__">Custom DoH URL</option>}
        </select></label>
        <label>Custom DoH URL (optional)<input aria-label="Manual DoH URL" type="url" value={dohURL === "auto" ? "" : dohURL} onChange={e => setDohURL(e.target.value)} placeholder="https://1.1.1.1/dns-query" /></label>
      </div>
      {mode === "VPN_PROXY" && <label>VPN upstream proxy<input aria-label="Manual VPN upstream" value={upstream} onChange={e => setUpstream(e.target.value)} placeholder="socks5://127.0.0.1:PORT or http://127.0.0.1:PORT" /></label>}
      {mode === "VPN_TUN" && <label>VPN tunnel interface<input value={iface} onChange={e => setIface(e.target.value)} placeholder="tun0 or wg0" /></label>}
      <label className="check"><input type="checkbox" checked={baseline} onChange={e => setBaseline(e.target.checked)} />Baseline: relay traffic unchanged</label>
      {baseline && <>
        <p>Baseline relays traffic unchanged over your chosen path. It replaces the selected method with 37/2. Untick Baseline to test your method.</p>
      </>}
      {!baseline && <>
        {steps.map((step, i) => {
          const adapter = capabilities.value.Methods.find(m => m.ID === step.Method);
          return <div className="controls" key={i}>
          <label>{steps.length === 1 ? "Firefox method" : `Method in chain ${i + 1}`}<select aria-label={`Manual method ${i + 1}`} value={step.Method} onChange={e => {
            const id = Number(e.target.value);
            change(steps.map((s, j) => i === j ? { Method: id, Variant: capabilities.value.Methods.find(m => m.ID === id)?.BrowserVariants[0] ?? 0 } : s));
          }}>{methods.value.map(m => {
            const cap = capabilities.value.Methods.find(c => c.ID === m.ID);
            return <option key={m.ID} value={m.ID}>{m.ID}. {browserMethodName(cap, m.Name)}{!cap?.BrowserCompatible ? " — no browser adapter" : cap.ManualCompatible === false ? " — automatic only" : ""}</option>;
          })}</select></label>
          <label>Variant<select aria-label={`Manual variant ${i + 1}`} value={step.Variant} onChange={e => change(steps.map((s, j) => i === j ? { ...s, Variant: Number(e.target.value) } : s))}>
            {adapter?.ObservationOnly ? <option value={0}>0. Observe unchanged HTTPS</option> : methods.value.find(m => m.ID === step.Method)?.Variants?.map((v, j) => { const supported = adapter?.BrowserVariants.includes(j); return <option key={j} value={j} disabled={!supported}>{j}. {v}{supported ? "" : " — unavailable for browser"}</option>; })}
          </select></label>
          <button disabled={steps.length === 1} onClick={() => change(steps.filter((_, j) => j !== i))}>Remove method {i + 1}</button>
        </div>; })}
        <div className="controls"><button disabled={steps.length >= 16 || observation} onClick={() => change([...steps, { Method: 38, Variant: 1 }])}>Add another method</button>
          {steps.length > 1 && <button onClick={async () => {
            setChecking(true); setCheck(null);
            try { setCheck(await api<Check>("/experiments/chain/compatibility", "POST", { Steps: steps })); }
            catch (e) { onError(e); } finally { setChecking(false); }
          }}>{checking ? "Checking browser chain…" : "Check browser chain"}</button>}</div>
        {check && <Notice error={!check.ExecutionAvailable}>Chain: {check.Status}. {check.Reasons.join(" ")}</Notice>}
        {steps.some(s => s.Method >= 1 && s.Method <= 5) && <>
          <label>Exact HTTPS target for raw TCP methods<input aria-label="Manual raw target" type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder="https://your-authorized-endpoint.example" /></label>
          <label>Same-length decoy SNI<input aria-label="Manual decoy SNI" value={decoy} onChange={e => { customDecoy.current = true; setDecoy(e.target.value); }} /></label>
          {decoySuggestion && <button type="button" onClick={() => { customDecoy.current = false; setDecoy(decoySuggestion); }}>Use suggested decoy: {decoySuggestion}</button>}
          {rawTCPSelected && decoyError && <p role="alert" className="micro">{decoyError}</p>}
          <p className="micro">Raw TCP methods require Linux CAP_NET_RAW and a direct or routed tunnel connection. They cannot run through a local SOCKS/HTTP VPN proxy or combine with TLS record methods.</p>
        </>}
      </>}
      {cleartext && <label>Exact authorized HTTP target<input aria-label="Manual HTTP target" type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder="http://your-authorized-endpoint.example" /></label>}
      {receiver && <label>Exact authorized HTTPS target for receiver methods<input aria-label="Manual receiver target" type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder="https://your-authorized-endpoint.example" /></label>}
      {observation && <label>Exact HTTPS target for observation<input aria-label="Manual observation target" type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder="https://your-authorized-endpoint.example" /></label>}
      {packetTarget && <label>Exact authorized HTTPS target for packet methods<input aria-label="Manual packet target" type="url" value={target} onChange={e => setTarget(e.target.value)} placeholder="https://your-authorized-endpoint.example" /></label>}
      <b>Selected · {browserSelectionLabel(selection)}</b>
      {steps.length === 1 && !baseline && <Notice>{selected?.Limitation || "Loading adapter limits…"}</Notice>}
      {steps.length === 1 && !baseline && selected?.DiagnosticVariants?.includes(steps[0].Variant) && <Notice>This variant is a diagnostic experiment and may prevent the page from loading. Its method result is reported separately from browsing success.</Notice>}
      <label className="check"><input type="checkbox" checked={authorized} onChange={e => setAuthorized(e.target.checked)} />I authorize processing my browser's test traffic with these settings.</label>
    </fieldset>}
    {!active && !starting && missing.length > 0 && <Notice><span>To enable Start Firefox proxy:</span><ul>{missing.map(reason => <li key={reason}>{reason}</li>)}</ul></Notice>}
    <div className="controls">
      <button disabled={busy || active || missing.length > 0} onClick={start}>{starting ? "Starting Firefox proxy…" : "Start Firefox proxy"}</button>
      <button disabled={stopping || (!active && !starting)} title={active || starting ? "Stop the Firefox proxy and close its connections" : "Start the Firefox proxy before stopping it"} onClick={async () => {
        setStopping(true); setError("");
        const revision = ++statusRevision.current;
        pendingStatus.current++;
        try {
          const value = await api<Status>("/live/browser/proxy/stop", "POST");
          if (revision === statusRevision.current) { setStatus(value); setPollError(""); }
        } catch (e) {
          if (revision === statusRevision.current) { setError(e instanceof Error ? e.message : String(e)); }
        } finally { pendingStatus.current--; setStopping(false); }
      }}>{status.State === "STOPPING" ? "Force stop Firefox proxy" : "Stop Firefox proxy"}</button>
      <b role="status">Proxy: {stopping ? "STOPPING" : starting ? "STARTING" : status.State}</b>
    </div>
    {[...errors].map(message => <Notice error key={message}>{message}</Notice>)}
    <p>In Firefox → Settings → Network Settings → Manual proxy configuration, set HTTP Proxy to <b>127.0.0.1</b>, port <b>{displayedPort}</b>, and enable <b>Also use this proxy for HTTPS</b>. Keep <b>localhost, 127.0.0.1</b> in “No proxy for” so the MedoDPI controls stay accessible.</p>
    {status.State === "RUNNING" && <Notice>Listening at {status.Proxy}. Browse now, then use Stop Firefox proxy to finish and save the evidence. The session lasts up to five minutes.</Notice>}
    {!!status.Progress?.Path?.Connections?.length && <p>Processed browser connections: {status.Progress.Path.Connections.length}</p>}
    {active && status.Progress && <details><summary>Proxy connections and method evidence</summary><pre className="json-view">{JSON.stringify(status.Progress, null, 2)}</pre></details>}
    <p className="micro">HTTP methods require http:// sites; TCP and TLS methods use HTTPS. Methods 7, 37 (variants 1–3), 38 and 39 can be chained in order. Reload with a new browser connection after each change; cached pages and existing TLS sessions do not test new settings. The proxy leaves TLS encrypted and does not measure Firefox page-load events.</p>
    <Notice>Browser proxy adapters operate before VPN encryption. Baseline and observation modes leave HTTPS unchanged. To experiment on the VPN's outer TCP packets, use VPN Manager → transport test. That adapter currently supports Method 3 only. An existing VPN can make a blocked website load even with the unchanged baseline; the baseline does not disable or replace your VPN.</Notice>
    {status.Result && <><button onClick={() => saveJSON(`firefox-proxy-${status.Result!.ID}.json`, status.Result)}>Export Firefox proxy report</button><LiveReport result={status.Result} onAnalyze={onAnalyze} onError={onError} /></>}
  </div>;
}
