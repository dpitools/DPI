import { useEffect, useState } from "react";
import { Download, Square } from "lucide-react";
import { api, upload } from "../../services/api";
import { subscribePolling } from "../../services/polling";
import { Badge, Notice } from "../../components/UI";
import { browserSelectionLabel } from "./browserCapabilities";
import type { Experiment, LiveExecution } from "../../types";

export const controlledLiveConfig = {
  LiveInterface: "lo",
  LiveTarget: "127.0.0.1",
  NetworkMode: "CONTROLLED_LAB",
};

export function LiveProfile() {
  return <div className="stack">
    <label>Live test profile<select aria-label="Live test profile" value="controlled-loopback" onChange={() => {}}>
      <option value="controlled-loopback">Application-owned Linux loopback laboratory</option>
    </select></label>
    <p className="micro">Interface: lo · Endpoint: 127.0.0.1, with a new owned test port. Capture uses the exact endpoint port and transport. Requires capture permissions. Maximum duration: 30 seconds; maximum capture: 12,000 packets per phase.</p>
  </div>;
}

export function StopLiveButton({ onError }: { onError: (e: unknown) => void }) {
  const [pending, setPending] = useState(false);
  const [running, setRunning] = useState<boolean | undefined>(undefined);
  useEffect(() => {
    let experiment: boolean | undefined, proxy: boolean | undefined;
    const refresh = () => setRunning(experiment || proxy ? true : experiment === undefined || proxy === undefined ? undefined : false);
    const stopExperiment = subscribePolling<{ Running: boolean }>("/experiments/status", value => {
      experiment = value.Running; refresh();
    }, () => { experiment = undefined; refresh(); });
    const stopProxy = subscribePolling<{ State: string }>("/live/browser/proxy/status", value => {
      proxy = value.State === "STARTING" || value.State === "RUNNING"; refresh();
    }, () => { proxy = undefined; refresh(); });
    const starting = () => setRunning(true);
    window.addEventListener("medodpi:experiment-starting", starting);
    return () => { stopExperiment(); stopProxy(); window.removeEventListener("medodpi:experiment-starting", starting); };
  }, []);
  return <button disabled={pending || running === false} title={running === undefined ? "Status unavailable; retry stopping the experiment" : running ? "Stop the active experiment and close its resources" : "No experiment is running"} onClick={async () => {
    setPending(true);
    try { await api("/experiments/cancel", "POST"); setRunning(false); window.dispatchEvent(new Event("medodpi:experiment-stopped")); } catch (e) { onError(e); }
    finally { setPending(false); }
  }}><Square size={14} />{pending ? "Stopping…" : "STOP experiment"}</button>;
}

export function LiveProgress({ method }: { method: number }) {
  const [progress, setProgress] = useState<{
    Method: number; Stage: string; Plan?: unknown;
    Pipeline?: {Name: string; State: string; Detail: string}[];
    Capture?: { State: string; Interface: string; Packets: number; Bytes: number; Error: string };
  } | null>(null);
  useEffect(() => {
    return subscribePolling<any>("/experiments/status", value => { if (value.Method === method) setProgress(value); });
  }, [method]);
  return <div className="stack" role="status" aria-live="polite">
    <b>{progress?.Stage || "Waiting for preflight"}</b>
    {!!progress?.Pipeline?.length && <table><thead><tr><th>STAGE</th><th>STATE</th><th>EVIDENCE</th></tr></thead><tbody>{progress.Pipeline.map((stage,i)=><tr key={stage.Name}><td>{i+1}. {stage.Name}</td><td>{stage.State}</td><td>{stage.Detail}</td></tr>)}</tbody></table>}
    {progress?.Capture && <p>Capture: {progress.Capture.State} · Interface: {progress.Capture.Interface || "not started"} · Packets: {progress.Capture.Packets} · Bytes: {progress.Capture.Bytes}</p>}
    {progress?.Capture?.Error && <Notice error>{progress.Capture.Error}</Notice>}
    {!!progress?.Plan && <details open><summary>Calculated execution plan</summary><pre className="json-view">{JSON.stringify(progress.Plan, null, 2)}</pre></details>}
  </div>;
}

type ObservationCounts = Record<"Connections" | "Handshakes" | "ClientSYN" | "PeerSYN" | "SYNACK" | "InboundResets" | "OutboundResets" | "BothOpened", number>;
type Observation = { ObservationOnly?: boolean; Scope: string; Current: ObservationCounts; PreviousHour?: { Runs: number; Totals: ObservationCounts } };
const observationLabels: Record<keyof ObservationCounts, string> = {
  Connections: "Upstream connections", Handshakes: "Observed TCP handshakes", ClientSYN: "Outgoing SYN packets", PeerSYN: "Incoming SYN packets",
  SYNACK: "SYN/ACK packets", InboundResets: "Incoming resets", OutboundResets: "Outgoing resets", BothOpened: "Flows with opening SYNs in both directions",
};

function BrowserObservations({ observation }: { observation: Observation }) {
  const history = observation.PreviousHour;
  return <section className="card padded stack">
    <h3>TCP observations</h3>
    <p>{observation.Scope}</p>
    {history && <p>{history.Runs === 0 ? "No matching observations in the preceding hour." : `Previous hour · ${history.Runs} matching ${history.Runs === 1 ? "session" : "sessions"} on this path`}</p>}
    <table><thead><tr><th>Measurement</th><th>This session</th>{!!history?.Runs && <th>Previous hour total</th>}</tr></thead>
      <tbody>{(Object.keys(observationLabels) as (keyof ObservationCounts)[]).map(key => <tr key={key}>
        <td>{observationLabels[key]}</td><td>{observation.Current[key]}</td>{!!history?.Runs && <td>{history.Totals[key]}</td>}
      </tr>)}</tbody></table>
  </section>;
}

export function LiveReport({ result, onAnalyze, onError }: {
  result: Experiment; onAnalyze: () => void; onError: (e: unknown) => void;
}) {
  const live: LiveExecution | undefined = result.Live;
  if (!live) return null;
  const browser = live.Browser as { Browser?: string; MainDocumentLoaded?: boolean; PageLoadCompleted?: boolean } | undefined;
  const config = result.Config;
  const selection = config?.Browser && browserSelectionLabel({ ...config.Browser, Method: config.Method, Variant: config.Variant, Chain: config.Chain, Target: config.Browser.URL });
  const manual = config?.Browser?.Browser === "manual" || browser?.Browser === "manual";
  const observation = result.MethodObservations as Observation | undefined;
  const errors = new Set([...(live.Errors || []), ...(live.MissingRequirements || []), result.Error].filter(Boolean));
  const duration = Date.parse(live.Ended) - Date.parse(live.Started);
  const websiteOutcome = result.Assessment?.Outcome || "";
  const websiteMeasured = !manual && (websiteOutcome.startsWith("PAGE_") || websiteOutcome.startsWith("BASELINE_PAGE_"));
  async function inspect(id: string, name: string) {
    try {
      const response = await fetch(`/api/v1/files/${encodeURIComponent(id)}?channel=primary`);
      if (!response.ok) throw Error("Live capture unavailable");
      await upload(new File([await response.blob()], name));
      onAnalyze();
    } catch (e) { onError(e); }
  }
  return <div className="stack">
    <h3>Live execution <Badge>{live.Status}</Badge></h3>
    {selection && <b>Recorded session · {selection}</b>}
    {(config?.Browser || browser || result.Assessment?.Level === "CLIENT_CAPTURE_AND_BROWSER_TELEMETRY") && result.Assessment && <div className="card padded stack" role="status" aria-live="polite">
      <h3>Website result: {websiteMeasured ? result.Assessment.ApplicationSucceeded ? "loaded" : "did not load" : manual && websiteOutcome === "MANUAL_BROWSER_RESULT_NOT_MEASURED" ? "check in your browser" : "not measured"}</h3>
      <b>{result.Assessment.Outcome}</b>
      {!errors.has(result.Assessment.Detail) && !observation?.ObservationOnly && <p>{result.Assessment.Detail}</p>}
      <p className="micro">{manual ? "The proxy cannot read Firefox page-load events. " : ""}A capture alone cannot establish why a website loaded or failed.</p>
    </div>}
    {observation?.ObservationOnly && observation.Current && <BrowserObservations observation={observation} />}
    <p>Interface: {live.Interface || "not selected"} · Endpoint: {live.Target || "not started"} · Duration: {Number.isFinite(duration) && duration >= 0 ? `${duration} ms` : "—"}</p>
    {[...errors].map(message => <Notice error key={message}>{message}</Notice>)}
    {!!live.Pipeline?.length && <table><thead><tr><th>STAGE</th><th>BACKEND STATE</th><th>EVIDENCE</th></tr></thead><tbody>{live.Pipeline.map((stage,i) => <tr key={stage.Name}><td>{i+1}. {stage.Name}</td><td>{stage.State}</td><td>{stage.Detail}</td></tr>)}</tbody></table>}
    <table><thead><tr><th>OBSERVATION</th><th>RESULT</th></tr></thead><tbody>
      {Object.entries(live.Outcome || {}).filter(([key, value]) => key !== "Detail" || (value !== result.Assessment?.Detail && !errors.has(value))).map(([key, value]) => <tr key={key}><td>{key}</td><td>{value}</td></tr>)}
    </tbody></table>
    <p>{live.CaptureCoverage}</p>
    {live.Captures?.map((capture, i) => <div className="stack" key={`${capture.FileID}-${i}`}>
      <b>{capture.Phase === "original" ? "Original traffic" : "Result traffic"} · {capture.Packets} packets · {capture.Bytes} bytes</b>
      <p className="mono micro">{capture.Filter}</p>
      {capture.FileID && <div className="controls">
        <a href={`/api/v1/files/${encodeURIComponent(capture.FileID)}?channel=primary`} download={capture.FileName}><Download size={14} /> PCAP — open in Wireshark</a>
        <button onClick={() => inspect(capture.FileID, capture.FileName)}>Inspect packets</button>
      </div>}
      <details><summary>Captured connection state and protocol analysis</summary><pre className="json-view">{JSON.stringify({ Flows: capture.Flows, ProtocolAnalysis: capture.ProtocolAnalysis }, null, 2)}</pre></details>
      <details><summary>Packet details{capture.PacketDetailsTruncated ? " (first 256; full capture in PCAP)" : ""}</summary><pre className="json-view">{JSON.stringify(capture.PacketDetails, null, 2)}</pre></details>
    </div>)}
    {!!live.Plans?.length && <details><summary>Validated method plans</summary><pre className="json-view">{JSON.stringify(live.Plans, null, 2)}</pre></details>}
    {!!live.Stages?.length && <details><summary>Execution log</summary><pre className="json-view">{JSON.stringify(live.Stages, null, 2)}</pre></details>}
  </div>;
}
