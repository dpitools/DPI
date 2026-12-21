import { useEffect, useRef, useState } from "react";
import { api, saveJSON, upload, url } from "../../services/api";
import { Badge, Notice } from "../../components/UI";
import type { CaptureFile } from "../../types";

type Target = {
  Name: string;
  IP: string;
  Port: number;
  Interfaces: string[];
  Modes: string[];
};
type Row = {
  Packet: number;
  FlowID: string;
  Source: string;
  Destination: string;
  Sequence: number;
  Acknowledgment: number;
  AdvertisedWindow: number;
  Flags: string;
  Analysis: {
    Classification: string;
    Explanation: string;
    Confidence: string;
    Window?: { Next: number; Size: number; Scale?: number };
  };
};
type Analysis = {
  Packets: number;
  TCPPackets: number;
  Resets: number;
  Retransmissions: number;
  OutOfOrder: number;
  Classes: Record<string, number>;
  Rows: Row[];
  RowsTruncated: boolean;
  Warnings: string[];
};
type CaptureEvidence = {
  FileID: string;
  SHA256: string;
  Interface: string;
  Direction: string;
  Location: string;
  Filter: string;
  Packets: number;
  Error: string;
  OffloadSnapshot: string;
  Limitations: string;
};
type LiveReport = {
  Construction: { Validated: boolean; Bytes: number; SHA256: string };
  Transmission: {
    Attempted: boolean;
    At: string;
    SocketReturnedSuccess: boolean;
    Error: string;
  };
  Captures: CaptureEvidence[];
  IncomingResponsePackets: number;
  IncomingACKPackets: number;
  IncomingDataPackets: number;
  ID: string;
  Profile: string;
  Mode: string;
  Interface: string;
  Target: string;
  Status: string;
  Connected: boolean;
  ProbeTransmitted: boolean;
  LegitimateTransmitted: boolean;
  ProbeCaptured: boolean;
  LegitimateCaptured: boolean;
  ClientPacketCount: number;
  ServerPacketCount: number | null;
  OriginalSequence: number;
  ExperimentalSequence: number;
  Acknowledgment: number;
  AdvertisedWindow: number;
  WindowScale: number | null;
  ServerObserved: string;
  TCPAccepted: string;
  ApplicationDelivered: string;
  Resets: number;
  Retransmissions: number;
  ConnectMS: number;
  ResponseBytes: number;
  Error: string;
  CaptureError: string;
  ClientCaptureID: string;
  Assumptions: string;
  DPIConclusion: string;
  Events: string[];
  Analysis: unknown;
};

export function Method01Workspace({
  onError,
  onAnalyze,
}: {
  onError: (e: unknown) => void;
  onAnalyze: () => void;
}) {
  const [settings, setSettings] = useState<{
    Enabled: boolean;
    Targets: Target[];
  }>({ Enabled: false, Targets: [] });
  const [targetName, setTargetName] = useState("");
  const [iface, setIface] = useState("");
  const [mode, setMode] = useState("DIRECT");
  const [profile, setProfile] = useState("A");
  const [payload, setPayload] = useState("MEDODPI_METHOD01_CONTROL\n");
  const [activated, setActivated] = useState(false);
  const [busy, setBusy] = useState(false);
  const [report, setReport] = useState<LiveReport | null>(null);
  const [history, setHistory] = useState<LiveReport[]>([]);
  const [progress, setProgress] = useState(0);
  const [files, setFiles] = useState<CaptureFile[]>([]);
  const [fileID, setFileID] = useState("");
  const [analysis, setAnalysis] = useState<Analysis | null>(null);
  const [selected, setSelected] = useState<Row | null>(null);
  const [serverID, setServerID] = useState("");
  const [serverAnalysis, setServerAnalysis] = useState<Analysis | null>(null);
  const [clientFlow, setClientFlow] = useState("");
  const [serverFlow, setServerFlow] = useState("");
  const [path, setPath] = useState("UNKNOWN");
  const [offset, setOffset] = useState("");
  const [comparison, setComparison] = useState<unknown>(null);
  const comparisonRequest = useRef<AbortController | null>(null);
  const [scenario, setScenario] = useState("C");
  const [next, setNext] = useState(10000);
  const [windowSize, setWindowSize] = useState(5000);
  const [ipv6, setIPv6] = useState(false);
  const [simulation, setSimulation] = useState<{
    CaptureID: string;
    Simulation: unknown;
  } | null>(null);
  const controller = useRef<AbortController | null>(null);
  const analysisRequests = useRef<{
    client: AbortController | null;
    server: AbortController | null;
  }>({ client: null, server: null });
  const target = settings.Targets.find((t) => t.Name === targetName);
  async function refresh() {
    const [s, h, f] = await Promise.all([
      api<typeof settings>("/method01/config"),
      api<LiveReport[]>("/method01/runs"),
      api<CaptureFile[]>("/files"),
    ]);
    setSettings({ ...s, Targets: s.Targets || [] });
    setHistory(h || []);
    setFiles(f || []);
  }
  useEffect(() => {
    refresh().catch(onError);
    return () => {
      controller.current?.abort();
      analysisRequests.current.client?.abort();
      analysisRequests.current.server?.abort();
      comparisonRequest.current?.abort();
    };
  }, []);
  useEffect(() => {
    setComparison(null);
    return () => comparisonRequest.current?.abort();
  }, [fileID, serverID, clientFlow, serverFlow, path, offset]);
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(() => {
      api<{ Running: boolean; Capture?: { Packets: number } }>(
        "/method01/status",
      )
        .then((s) => setProgress(s.Capture?.Packets || 0))
        .catch(() => {});
    }, 500);
    return () => clearInterval(timer);
  }, [busy]);
  async function run() {
    const abort = new AbortController();
    controller.current = abort;
    setBusy(true);
    setReport(null);
    setProgress(0);
    try {
      setReport(
        await api<LiveReport>(
          "/method01/live",
          "POST",
          {
            TargetName: targetName,
            Interface: iface,
            Mode: mode,
            Profile: profile,
            Payload: payload,
            Activated: activated,
          },
          abort.signal,
        ),
      );
      await refresh();
    } catch (e) {
      if (!abort.signal.aborted) onError(e);
    } finally {
      setBusy(false);
      controller.current = null;
      setActivated(false);
    }
  }
  async function inspect(id: string, server = false) {
    const side = server ? "server" : "client";
    analysisRequests.current[side]?.abort();
    const abort = new AbortController();
    analysisRequests.current[side] = abort;
    comparisonRequest.current?.abort();
    setComparison(null);
    if (server) {
      setServerID(id);
      setServerAnalysis(null);
      setServerFlow("");
    } else {
      setFileID(id);
      setAnalysis(null);
      setSelected(null);
      setClientFlow("");
    }
    if (!id) return;
    try {
      const a = await api<Analysis>("/method01/analyze", "POST", {
        FileID: id,
      }, abort.signal);
      if (abort.signal.aborted) return;
      if (server) {
        setServerAnalysis(a);
      } else {
        setAnalysis(a);
      }
    } catch (e) {
      if (!abort.signal.aborted) onError(e);
    }
  }
  async function addFile(file: File, server = false) {
    try {
      const f = await upload(file);
      await refresh();
      await inspect(f.FileID, server);
    } catch (e) {
      onError(e);
    }
  }
  async function compare() {
    comparisonRequest.current?.abort();
    const abort = new AbortController();
    comparisonRequest.current = abort;
    setComparison(null);
    try {
      const value = await api("/method01/compare", "POST", {
        ClientFileID: fileID,
        ServerFileID: serverID,
        ClientFlowID: clientFlow,
        ServerFlowID: serverFlow,
        Path: path,
        ClockOffsetMS: offset === "" ? null : Number(offset),
      }, abort.signal);
      if (!abort.signal.aborted) setComparison(value);
    } catch (e) {
      if (!abort.signal.aborted) onError(e);
    }
  }
  const fileOptions = files.map((f) => (
    <option key={f.ID} value={f.ID}>
      {f.Name} ({f.Kind})
    </option>
  ));
  const flowOptions = (a: Analysis | null) =>
    [...new Set(a?.Rows.map((r) => r.FlowID) || [])].map((id) => (
      <option key={id} value={id}>
        {id}
      </option>
    ));
  return (
    <div className="stack">
      <div className="card padded stack">
        <h3>Method 1 — client live experiment</h3>
        <p>
          Dedicated test connections only. A sends normal data; B sends one
          out-of-window segment; C sends the experimental segment and then the
          same legitimate bytes. No destination software is required by MedoDPI.
        </p>
        {!settings.Enabled && (
          <Notice>
            Live mode is disabled. Configure your owned destinations in a JSON
            allowlist and launch the app with MEDODPI_METHOD01_CONFIG. See
            README_METHOD01.md. Offline analysis remains available.
          </Notice>
        )}
        <div className="two-col">
          <label>
            Configured destination
            <select
              value={targetName}
              disabled={busy}
              onChange={(e) => {
                setTargetName(e.target.value);
                setIface("");
              }}
            >
              <option value="">Select configured server</option>
              {settings.Targets.map((t) => (
                <option key={t.Name} value={t.Name}>
                  {t.Name} — {t.IP}:{t.Port}
                </option>
              ))}
            </select>
          </label>
          <label>
            Experiment profile
            <select
              value={profile}
              disabled={busy}
              onChange={(e) => setProfile(e.target.value)}
            >
              <option value="A">A — Normal baseline</option>
              <option value="B">B — Single out-of-window segment</option>
              <option value="C">C — Experimental then legitimate data</option>
            </select>
          </label>
          <label>
            Selected interface
            <select
              value={iface}
              disabled={busy}
              onChange={(e) => setIface(e.target.value)}
            >
              <option value="">Select allowed interface</option>
              {target?.Interfaces.map((i) => (
                <option key={i}>{i}</option>
              ))}
            </select>
          </label>
          <label>
            Traffic path
            <select
              value={mode}
              disabled={busy}
              onChange={(e) => setMode(e.target.value)}
            >
              {(target?.Modes || ["DIRECT", "VPN"]).map((m) => (
                <option key={m}>{m}</option>
              ))}
            </select>
          </label>
        </div>
        <label>
          Controlled payload (maximum 512 UTF-8 bytes)
          <textarea
            value={payload}
            disabled={busy}
            onChange={(e) => setPayload(e.target.value)}
            rows={3}
          />
        </label>
        <label>
          <input
            type="checkbox"
            checked={activated}
            disabled={busy}
            onChange={(e) => setActivated(e.target.checked)}
          />{" "}
          Activate this live test against my configured authorized destination
        </label>
        <div className="controls">
          <button
            className="primary"
            disabled={
              busy ||
              !settings.Enabled ||
              !activated ||
              !target ||
              !iface ||
              !target.Modes.includes(mode) ||
              !payload ||
              new TextEncoder().encode(payload).length > 512
            }
            onClick={run}
          >
            {busy
              ? `Running profile ${profile} · ${progress} client packets`
              : `Run live profile ${profile}`}
          </button>
          {busy && (
            <button onClick={() => controller.current?.abort()}>Stop</button>
          )}
          <button disabled={busy} onClick={() => refresh().catch(onError)}>
            Refresh tests
          </button>
        </div>
        <Notice>
          Client-only evidence cannot establish what the destination TCP stack
          or application accepted, or why an intermediary dropped a packet. A
          response is recorded separately. DIRECT/VPN is your selected path;
          encrypted outer VPN traffic is different from the inner TCP
          experiment.
        </Notice>
        {report && (
          <>
            <div className="controls">
              <Badge>LIVE</Badge>
              <Badge>Profile {report.Profile}</Badge>
              <Badge>{report.Status.replaceAll("_", " ")}</Badge>
              <Badge>{report.Mode}</Badge>
            </div>
            <div className="table-wrap">
              <table>
                <tbody>
                  {[
                    [
                      "Interface / destination",
                      `${report.Interface} → ${report.Target}`,
                    ],
                    ["TCP connection", String(report.Connected)],
                    ["Client packets", report.ClientPacketCount],
                    ["Original SEQ", report.OriginalSequence],
                    [
                      "Experimental SEQ",
                      report.Profile === "A"
                        ? "—"
                        : report.ExperimentalSequence,
                    ],
                    ["ACK", report.Acknowledgment],
                    ["Server advertised window", report.AdvertisedWindow],
                    [
                      "Negotiated server scale",
                      report.WindowScale ?? "not negotiated",
                    ],
                    [
                      "Experimental packet sent / captured",
                      `${report.ProbeTransmitted} / ${report.ProbeCaptured}`,
                    ],
                    [
                      "Legitimate bytes sent / captured",
                      `${report.LegitimateTransmitted} / ${report.LegitimateCaptured}`,
                    ],
                    [
                      "Server packets",
                      report.ServerPacketCount ?? "UNVERIFIED",
                    ],
                    ["Server observed probe", report.ServerObserved],
                    ["Destination TCP acceptance", report.TCPAccepted],
                    [
                      "Destination application delivery",
                      report.ApplicationDelivered,
                    ],
                    [
                      "Incoming response packets / ACKs / data packets",
                      `${report.IncomingResponsePackets} / ${report.IncomingACKPackets} / ${report.IncomingDataPackets}`,
                    ],
                    ["Response bytes observed", report.ResponseBytes],
                    ["Retransmissions (inferred)", report.Retransmissions],
                    ["RST packets observed", report.Resets],
                    ["Connection latency (ms)", report.ConnectMS.toFixed(2)],
                    ["DPI conclusion", report.DPIConclusion],
                  ].map(([k, v]) => (
                    <tr key={String(k)}>
                      <th>{k}</th>
                      <td className="mono">{v}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {(report.Error || report.CaptureError) && (
              <Notice error>
                {[report.Error, report.CaptureError].filter(Boolean).join("; ")}
              </Notice>
            )}
            <p className="micro">{report.Assumptions}</p>
            <div className="controls">
              {["json", "csv", "html"].map((format) => (
                <a
                  className="button"
                  key={format}
                  href={url(`/method01/runs/${report.ID}?format=${format}`)}
                >
                  Export {format.toUpperCase()}
                </a>
              ))}
              {report.ClientCaptureID && (
                <a
                  className="button"
                  href={url("/files/" + report.ClientCaptureID)}
                >
                  Client PCAP
                </a>
              )}
            </div>
            <h4>Independent interface observations</h4>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Capture location</th>
                    <th>Interface / direction</th>
                    <th>Packets</th>
                    <th>Evidence</th>
                  </tr>
                </thead>
                <tbody>
                  {(report.Captures || []).map((c) => (
                    <tr key={c.FileID || c.Interface + c.Direction}>
                      <td>{c.Location}</td>
                      <td>
                        {c.Interface} / {c.Direction}
                      </td>
                      <td>{c.Packets}</td>
                      <td>
                        {c.Error || "Observed at local capture hook"}{" "}
                        {c.FileID && (
                          <a href={url("/files/" + c.FileID)}>PCAP</a>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <details>
              <summary>
                Construction, transmission attempt, capture filters and offload
                observations
              </summary>
              <pre className="json-view">
                {JSON.stringify(
                  {
                    construction: report.Construction,
                    transmissionAttempt: report.Transmission,
                    interfaceObservations: report.Captures,
                  },
                  null,
                  2,
                )}
              </pre>
            </details>
            <details>
              <summary>Window analysis and execution events</summary>
              <pre className="json-view">
                {JSON.stringify(
                  { analysis: report.Analysis, events: report.Events },
                  null,
                  2,
                )}
              </pre>
            </details>
          </>
        )}
        {history.length > 0 && (
          <label>
            Saved live tests
            <select
              value={report?.ID || ""}
              onChange={(e) =>
                setReport(history.find((r) => r.ID === e.target.value) || null)
              }
            >
              <option value="">Select a test</option>
              {history.map((r) => (
                <option key={r.ID} value={r.ID}>
                  {r.ID} · {r.Profile} · {r.Mode} · {r.Status}
                </option>
              ))}
            </select>
          </label>
        )}
      </div>
      <div className="card padded stack">
        <h3>Passive TCP window analysis</h3>
        <p>
          Use the existing Capture and Packet Analyzer screens for live
          interface discovery, BPF filters, protocol inspection and simultaneous
          inner/outer VPN captures. Analyze a saved capture below; the original
          stays unchanged.
        </p>
        <div className="controls">
          <button onClick={onAnalyze}>Open packet analyzer</button>
          <select
            aria-label="Client capture"
            value={fileID}
            onChange={(e) => inspect(e.target.value)}
          >
            <option value="">Select client capture</option>
            {fileOptions}
          </select>
          <label>
            Import client PCAP
            <input
              type="file"
              accept=".pcap,.pcapng,.cap"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (f) addFile(f);
              }}
            />
          </label>
        </div>
        {analysis && (
          <>
            <p>
              {analysis.TCPPackets} TCP packets · {analysis.Retransmissions}{" "}
              retransmissions · {analysis.Resets} RST packets ·{" "}
              {analysis.OutOfOrder} out-of-order observations
            </p>
            <p>
              {Object.entries(analysis.Classes)
                .map(([k, v]) => `${k}: ${v}`)
                .join(" · ")}
            </p>
            {analysis.RowsTruncated && (
              <Notice>
                Table retains the first 4,000 TCP rows. Counters cover the full
                streamed archive; comparison covers retained rows only.
              </Notice>
            )}
            <div
              className="table-wrap"
              style={{ maxHeight: 360, overflow: "auto" }}
            >
              <table>
                <thead>
                  <tr>
                    <th>Packet / Flow</th>
                    <th>Direction</th>
                    <th>SEQ / ACK</th>
                    <th>Window</th>
                    <th>Classification</th>
                  </tr>
                </thead>
                <tbody>
                  {analysis.Rows.map((row) => (
                    <tr key={row.Packet} onClick={() => setSelected(row)}>
                      <td>
                        {row.Packet}
                        <small>{row.FlowID}</small>
                      </td>
                      <td>
                        {row.Source}
                        <small>→ {row.Destination}</small>
                      </td>
                      <td>
                        {row.Sequence}
                        <small>{row.Acknowledgment}</small>
                      </td>
                      <td>{row.AdvertisedWindow}</td>
                      <td>{row.Analysis.Classification}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {selected && (
              <>
                <p>{selected.Analysis.Explanation}</p>
                <pre className="json-view">
                  {JSON.stringify(selected, null, 2)}
                </pre>
              </>
            )}
            <button
              onClick={() =>
                saveJSON("method01-passive-analysis.json", analysis)
              }
            >
              Export analysis JSON
            </button>
          </>
        )}
      </div>
      <div className="card padded stack">
        <h3>Offline experiments A / B / C</h3>
        <p>
          Generated packets are saved as SIMULATED PCAPs and never transmitted.
        </p>
        <div className="two-col">
          <label>
            Scenario
            <select
              value={scenario}
              onChange={(e) => setScenario(e.target.value)}
            >
              <option value="A">A — Original baseline</option>
              <option value="B">B — Experimental segment</option>
              <option value="C">C — Both segments</option>
            </select>
          </label>
          <label>
            Next expected sequence
            <input
              type="number"
              min={0}
              max={4294967295}
              value={next}
              onChange={(e) => setNext(Number(e.target.value))}
            />
          </label>
          <label>
            Receive window (bytes)
            <input
              type="number"
              min={0}
              max={1073725440}
              value={windowSize}
              onChange={(e) => setWindowSize(Number(e.target.value))}
            />
          </label>
          <label>
            <input
              type="checkbox"
              checked={ipv6}
              onChange={(e) => setIPv6(e.target.checked)}
            />{" "}
            IPv6 fixture
          </label>
        </div>
        <button
          onClick={async () => {
            try {
              setSimulation(
                await api("/method01/simulate", "POST", {
                  Scenario: scenario,
                  Sequence: next,
                  Acknowledgment: 8500,
                  Next: next,
                  Window: windowSize,
                  Payload: payload,
                  IPv6: ipv6,
                }),
              );
              await refresh();
            } catch (e) {
              onError(e);
            }
          }}
        >
          Run offline scenario {scenario}
        </button>
        {simulation && (
          <>
            <pre className="json-view">
              {JSON.stringify(simulation.Simulation, null, 2)}
            </pre>
            <div className="controls">
              <a
                className="button"
                href={url("/files/" + simulation.CaptureID)}
              >
                Synthetic PCAP
              </a>
              <button
                onClick={() => saveJSON("method01-simulation.json", simulation)}
              >
                Simulation JSON
              </button>
            </div>
          </>
        )}
      </div>
      <div className="card padded stack">
        <h3>Optional client/server capture comparison</h3>
        <p>
          No destination agent is required. If an independent server capture is
          available, import it and select the corresponding flow IDs. Otherwise
          server observations remain unverified.
        </p>
        <div className="controls">
          <select
            aria-label="Server capture"
            value={serverID}
            onChange={(e) => inspect(e.target.value, true)}
          >
            <option value="">Select optional server capture</option>
            {fileOptions}
          </select>
          <label>
            Import server PCAP
            <input
              type="file"
              accept=".pcap,.pcapng,.cap"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (f) addFile(f, true);
              }}
            />
          </label>
        </div>
        <div className="two-col">
          <label>
            Client flow
            <select
              aria-label="Client flow"
              value={clientFlow}
              onChange={(e) => setClientFlow(e.target.value)}
            >
              <option value="">Select flow</option>
              {flowOptions(analysis)}
            </select>
          </label>
          <label>
            Server flow
            <select
              aria-label="Server flow"
              value={serverFlow}
              onChange={(e) => setServerFlow(e.target.value)}
            >
              <option value="">Select flow</option>
              {flowOptions(serverAnalysis)}
            </select>
          </label>
          <label>
            Path
            <select value={path} onChange={(e) => setPath(e.target.value)}>
              <option>UNKNOWN</option>
              <option>DOMESTIC</option>
              <option>INTERNATIONAL</option>
            </select>
          </label>
          <label>
            Server-minus-client clock offset (ms, optional)
            <input
              type="number"
              value={offset}
              onChange={(e) => setOffset(e.target.value)}
            />
          </label>
        </div>
        <button
          disabled={!clientFlow || !serverFlow}
          onClick={compare}
        >
          Compare selected flows
        </button>
        {comparison != null && (
          <>
            <pre className="json-view">
              {JSON.stringify(comparison, null, 2)}
            </pre>
            <button
              onClick={() =>
                saveJSON("method01-capture-comparison.json", comparison)
              }
            >
              Export comparison JSON
            </button>
          </>
        )}
      </div>
    </div>
  );
}
