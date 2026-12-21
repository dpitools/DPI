import { controlledLiveConfig, LiveProfile, LiveProgress, LiveReport } from "./LiveSession";
import { useEffect, useRef, useState } from "react";
import { Download, Filter, Play, RefreshCw, Upload } from "lucide-react";
import { api, saveJSON, url, upload } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Badge, Busy, Empty, Notice, bytes } from "../../components/UI";
import type {
  Compatibility,
  Experiment,
  Method,
  ResearchArtifact,
  Dependency,
  EndpointObservation,
  ParserProfile,
  ParserReport,
  ResearchReference,
} from "../../types";

export function shortValue(value: unknown): string {
  const text =
    value === undefined
      ? "[missing]"
      : typeof value === "string"
        ? value
        : JSON.stringify(value);
  return (text ?? "null").slice(0, 1200);
}
export function JsonDetails({
  title,
  value,
  open = false,
}: {
  title: string;
  value: unknown;
  open?: boolean;
}) {
  if (value === undefined || value === null) return null;
  return (
    <details className="research-details" open={open}>
      <summary>{title}</summary>
      <pre className="json-view">{JSON.stringify(value, null, 2)}</pre>
    </details>
  );
}
export function ComparisonView({ report }: { report: ParserReport }) {
  return (
    <section
      className="stack research-comparison"
      aria-label="Parser comparison results"
    >
      <div className="section-heading">
        <h3>Parser interpretation comparison</h3>
        <Badge tone={report.Differences?.length ? "amber" : "green"}>
          {report.Differences?.length || 0} exact differences
        </Badge>
      </div>
      <p className="micro">
        Original artifact: {bytes(report.InputBytes)}{" "}
        <code className="research-hash">{report.ArtifactSHA256}</code>
      </p>
      <Notice>{report.Evidence}</Notice>
      {report.Truncated && (
        <Notice error>
          The difference list reached its display bound. Download the report and
          inspect individual parser results.
        </Notice>
      )}
      {!!report.Differences?.length && (
        <div className="table-wrap">
          <table className="research-differences">
            <thead>
              <tr>
                <th>FIELD / BOUNDARY</th>
                <th>LEFT PROFILE / VALUE</th>
                <th>RIGHT PROFILE / VALUE</th>
              </tr>
            </thead>
            <tbody>
              {report.Differences.map((d, i) => (
                <tr key={i}>
                  <td>
                    <code>{d.Path}</code>
                  </td>
                  <td>
                    <Badge>{d.LeftProfile}</Badge>
                    <pre>{shortValue(d.Left)}</pre>
                  </td>
                  <td>
                    <Badge>{d.RightProfile}</Badge>
                    <pre>{shortValue(d.Right)}</pre>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="research-parser-grid">
        {(report.Results || []).map((r, i) => (
          <div className="card padded" key={r.Profile + i}>
            <div className="section-heading">
              <h3>{r.Profile}</h3>
              <Badge tone={r.Complete ? "green" : "amber"}>
                {r.Complete ? "Complete parse" : "Incomplete / rejected"}
              </Badge>
            </div>
            <p>
              {r.Implementation} / {r.Version}
            </p>
            <p className="micro">
              {r.Unconsumed} unconsumed bytes. Parser acceptance is separate
              from endpoint acceptance.
            </p>
            {(r.Errors || []).map((e, n) => (
              <Notice error key={n}>
                Offset {e.Offset}: {e.Message}
              </Notice>
            ))}
            {(r.Warnings || []).map((w, n) => (
              <p className="packet-warning" key={n}>
                {w}
              </p>
            ))}
            {!!r.Boundaries?.length && (
              <details className="research-details">
                <summary>
                  Message, record and frame boundaries ({r.Boundaries.length})
                </summary>
                <table>
                  <thead>
                    <tr>
                      <th>KIND</th>
                      <th>START</th>
                      <th>END (EXCLUSIVE)</th>
                    </tr>
                  </thead>
                  <tbody>
                    {r.Boundaries.map((b, n) => (
                      <tr key={n}>
                        <td>{b.Kind}</td>
                        <td>{b.Start}</td>
                        <td>{b.End}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </details>
            )}
            <JsonDetails title="Original parsed fields" value={r.Fields} />
            <JsonDetails
              title="Normalized interpretation"
              value={r.Normalized}
            />
          </div>
        ))}
      </div>
    </section>
  );
}
export function EndpointView({
  title,
  value,
}: {
  title: string;
  value?: EndpointObservation;
}) {
  if (!value)
    return (
      <div className="card padded">
        <h3>{title}</h3>
        <Notice>No endpoint measurement was collected for this run.</Notice>
      </div>
    );
  return (
    <div className="card padded research-endpoint">
      <div className="section-heading">
        <h3>{title}</h3>
        <Badge tone={value.ApplicationSucceeded ? "green" : "amber"}>
          {value.Outcome}
        </Badge>
      </div>
      <p>
        {value.Implementation} / {value.Version}
      </p>
      <dl>
        {Object.entries({
          Address: value.Address,
          "Protocol accepted": String(value.ProtocolAccepted),
          "TLS handshake complete": String(value.HandshakeComplete),
          "Application response validated": String(value.ApplicationSucceeded),
          "Duration (ms)": value.DurationMS,
          "Input / wire bytes": `${value.InputBytes} / ${value.WireBytes}`,
          "Write chunks": value.WriteChunks,
          "Request SHA256": value.RequestSHA256,
          "Response SHA256": value.ResponseSHA256,
          "Expected response SHA256": value.ExpectedResponseSHA256,
        }).map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd className="research-hash">{v || "unavailable"}</dd>
          </div>
        ))}
      </dl>
      {value.Error && <Notice error>{value.Error}</Notice>}
      <JsonDetails title="Endpoint TLS observations" value={value.TLS} />
      <JsonDetails title="Live method endpoint evidence" value={value.MethodEvidence} />
    </div>
  );
}
export function supportsProtocol(profile: ParserProfile, protocol: string) {
  const family = protocol.toUpperCase();
  return (profile.Protocols || []).some(
    (p) =>
      p.toUpperCase() === family ||
      p.toUpperCase().startsWith(family + "/") ||
      (family === "HTTP" && p.toLowerCase() === "h2c"),
  );
}
function decodeInput(input: string, encoding: string): Uint8Array {
  if (encoding === "base64") {
    const decoded = atob(input.replace(/\s/g, ""));
    return Uint8Array.from(decoded, (c) => c.charCodeAt(0));
  }
  const text =
    encoding === "escaped"
      ? input.replace(/\\(r|n|t|\\)/g, (_, c: string) =>
          c === "r" ? "\r" : c === "n" ? "\n" : c === "t" ? "\t" : "\\",
        )
      : input;
  return new TextEncoder().encode(text);
}
function toBase64(bytes: Uint8Array): string {
  let value = "";
  for (let i = 0; i < bytes.length; i += 32768)
    value += String.fromCharCode(...bytes.subarray(i, i + 32768));
  return btoa(value);
}
function saveArtifact(bytes: Uint8Array) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([new Uint8Array(bytes)], { type: "application/octet-stream" }),
  );
  a.download = "parser-original-input.bin";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
export function ParserWorkbench({
  onError,
}: {
  onError: (e: unknown) => void;
}) {
  const profiles = useResource<ParserProfile[]>("/parsers", [], []);
  const [protocol, setProtocol] = useState("HTTP"),
    [encoding, setEncoding] = useState("escaped"),
    [transport, setTransport] = useState("udp"),
    [input, setInput] = useState(
      "POST /lab HTTP/1.1\\r\\nHost: example.test\\r\\nContent-Length: 4\\r\\nTransfer-Encoding: chunked\\r\\n\\r\\n0\\r\\n\\r\\n",
    ),
    [selected, setSelected] = useState<string[]>([]),
    [result, setResult] = useState<ParserReport | null>(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const controller = useRef<AbortController | null>(null),
    original = useRef<Uint8Array>(new Uint8Array());
  const available = profiles.value.filter((p) => supportsProtocol(p, protocol));
  const profileKey = available.map((p) => p.ID).join("|");
  useEffect(() => {
    setSelected(
      available.slice(0, Math.min(4, available.length)).map((p) => p.ID),
    );
    setResult(null);
  }, [protocol, profileKey]);
  useEffect(() => () => controller.current?.abort(), []);
  function clearResult() {
    setResult(null);
    setError("");
  }
  async function compare() {
    setError("");
    setBusy(true);
    setResult(null);
    controller.current?.abort();
    const abort = new AbortController();
    controller.current = abort;
    try {
      const bytes = decodeInput(input, encoding);
      if (!bytes.length || bytes.length > 1024 * 1024)
        throw Error("Input must contain 1 through 1,048,576 bytes");
      original.current = bytes;
      const report = await api<ParserReport>(
        "/parsers/compare",
        "POST",
        {
          Protocol: protocol,
          InputBase64: toBase64(bytes),
          Profiles: selected,
          Transport: transport,
        },
        abort.signal,
      );
      if (!abort.signal.aborted) setResult(report);
    } catch (e) {
      if (!abort.signal.aborted)
        setError(e instanceof Error ? e.message : String(e));
    } finally {
      if (!abort.signal.aborted) setBusy(false);
    }
  }
  return (
    <div className="stack research-tools">
      <Notice>
        Compare the same original bytes under named parser profiles. A parser
        disagreement does not establish endpoint success or real-censor
        equivalence.
      </Notice>
      <div className="card padded stack">
        <div className="section-heading">
          <h3>Parser workbench</h3>
          <button onClick={profiles.refresh} disabled={busy}>
            <RefreshCw size={14} />
            Refresh profiles
          </button>
        </div>
        {profiles.error && <Notice error>{profiles.error}</Notice>}
        <div className="three-col">
          <label>
            Research protocol
            <select
              aria-label="Research protocol"
              value={protocol}
              disabled={busy}
              onChange={(e) => {
                setProtocol(e.target.value);
                clearResult();
              }}
            >
              <option>HTTP</option>
              <option>DNS</option>
              <option>TLS</option>
              <option>QUIC</option>
            </select>
          </label>
          <label>
            Input encoding
            <select
              aria-label="Input encoding"
              value={encoding}
              disabled={busy}
              onChange={(e) => {
                setEncoding(e.target.value);
                clearResult();
              }}
            >
              <option value="escaped">Text with \\r, \\n, \\t escapes</option>
              <option value="text">Literal UTF-8 text</option>
              <option value="base64">Base64 original bytes</option>
            </select>
          </label>
          {protocol === "DNS" && (
            <label>
              DNS transport
              <select
                value={transport}
                disabled={busy}
                onChange={(e) => {
                  setTransport(e.target.value);
                  clearResult();
                }}
              >
                <option value="udp">UDP message</option>
                <option value="tcp">TCP length-prefixed messages</option>
              </select>
            </label>
          )}
        </div>
        <label>
          Original test artifact
          <textarea
            aria-label="Original test artifact"
            className="research-input mono"
            value={input}
            disabled={busy}
            onChange={(e) => {
              setInput(e.target.value);
              clearResult();
            }}
            rows={7}
            spellCheck={false}
          />
        </label>
        <label className="research-file">
          <Upload size={15} />
          Use a local artifact (up to 1 MiB)
          <input
            type="file"
            disabled={busy}
            onChange={async (e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (!f) return;
              try {
                if (f.size > 1024 * 1024) throw Error("Artifact exceeds 1 MiB");
                setInput(toBase64(new Uint8Array(await f.arrayBuffer())));
                setEncoding("base64");
                clearResult();
              } catch (error) {
                onError(error);
              }
            }}
          />
        </label>
        <fieldset className="research-profile-list">
          <legend>Parser profiles</legend>
          {available.length ? (
            available.map((p) => (
              <label className="check" key={p.ID}>
                <input
                  type="checkbox"
                  disabled={busy}
                  checked={selected.includes(p.ID)}
                  onChange={(e) => {
                    setSelected((v) =>
                      e.target.checked
                        ? [...v, p.ID]
                        : v.filter((id) => id !== p.ID),
                    );
                    clearResult();
                  }}
                />
                <span>
                  <b>{p.Name}</b>{" "}
                  {p.Experimental && (
                    <Badge tone="amber">EXPERIMENTAL MODEL</Badge>
                  )}
                  <small>
                    {p.Implementation} / {p.Version}. {p.Framing}. Host rule:{" "}
                    {p.HostRule}
                  </small>
                  <small>{p.Limitations}</small>
                </span>
              </label>
            ))
          ) : (
            <p>No parser profiles are available for this protocol.</p>
          )}
        </fieldset>
        {error && <Notice error>{error}</Notice>}
        <button
          className="primary"
          disabled={busy || selected.length < 2 || !input}
          onClick={compare}
        >
          {busy ? <Busy /> : <Play size={15} />}Compare parser interpretations
        </button>
      </div>
      {result && (
        <div className="card padded stack">
          <div className="controls">
            <button onClick={() => saveJSON("parser-comparison.json", result)}>
              <Download size={14} />
              Download comparison
            </button>
            <button onClick={() => saveArtifact(original.current)}>
              <Download size={14} />
              Download original bytes
            </button>
          </div>
          <ComparisonView report={result} />
        </div>
      )}
    </div>
  );
}
export function DependencyExplorer() {
  const r = useResource<Dependency[]>("/research/dependencies", [], []);
  return (
    <div className="card padded stack">
      <div className="section-heading">
        <h3>Shared research dependencies</h3>
        <button onClick={r.refresh}>
          <RefreshCw size={14} />
          Refresh
        </button>
      </div>
      <Notice>
        Availability applies to the listed execution modes. An offline parser
        being available does not make live laboratory execution available.
      </Notice>
      {r.error && <Notice error>{r.error}</Notice>}
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>DEPENDENCY</th>
              <th>DESCRIPTION</th>
              <th>AVAILABILITY</th>
              <th>MODES / REASON</th>
            </tr>
          </thead>
          <tbody>
            {r.value.map((d) => (
              <tr key={d.ID}>
                <td>
                  <code>{d.ID}</code>
                </td>
                <td>{d.Description}</td>
                <td>
                  <Badge tone={d.Available ? "green" : "amber"}>
                    {d.Available ? "AVAILABLE" : "UNAVAILABLE"}
                  </Badge>
                </td>
                <td>
                  {d.Modes?.join(", ")}
                  <small>{d.Reason}</small>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {r.busy && <Busy />}
    </div>
  );
}
function safeLink(value?: string) {
  try {
    const u = new URL(value || "");
    return u.protocol === "https:" || u.protocol === "http:"
      ? u.href
      : undefined;
  } catch {
    return undefined;
  }
}
export function EvidenceExplorer() {
  const r = useResource<ResearchReference[]>("/research/evidence", [], []),
    [query, setQuery] = useState(""),
    [kind, setKind] = useState("all");
  const kinds = [
    ...new Set(r.value.map((v) => v.Kind || "Unclassified")),
  ].sort();
  const rows = r.value.filter(
    (v) =>
      (kind === "all" || (v.Kind || "Unclassified") === kind) &&
      JSON.stringify(v).toLowerCase().includes(query.toLowerCase()),
  );
  return (
    <div className="stack">
      <Notice>
        Historical research, protocol standards, hypotheses and current
        measurements are distinct evidence classes. A source publication is not
        a new field measurement by MedoDPI.
      </Notice>
      <div className="card padded stack">
        <div className="section-heading">
          <h3>Research evidence explorer</h3>
          <button onClick={r.refresh}>
            <RefreshCw size={14} />
            Refresh sources
          </button>
        </div>
        <div className="controls research-filters">
          <Filter size={15} />
          <input
            aria-label="Search research evidence"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search source, country or limitation"
          />
          <select
            aria-label="Evidence source kind"
            value={kind}
            onChange={(e) => setKind(e.target.value)}
          >
            <option value="all">All source kinds</option>
            {kinds.map((k) => (
              <option key={k}>{k}</option>
            ))}
          </select>
          <Badge>{rows.length} sources</Badge>
        </div>
        {r.error && <Notice error>{r.error}</Notice>}
        {rows.map((v) => (
          <article className="card padded research-evidence" key={v.ID}>
            <Badge tone="amber">{v.Kind || "UNCLASSIFIED"}</Badge>
            {v.EvidenceLevel && <Badge>{v.EvidenceLevel}</Badge>}
            <h3>{v.Title || v.ID}</h3>
            {v.FieldValidatedByMedoDPI === false && (
              <p className="micro">No field validation by MedoDPI</p>
            )}
            <p className="micro">
              <code>{v.ID}</code> / Published:{" "}
              {v.PublicationDate || v.Date || "unknown"} / Measurement:{" "}
              {v.MeasurementDate || v.ExperimentDate || "not reported"}
            </p>
            <dl>
              <div>
                <dt>Country / environment</dt>
                <dd>
                  {v.Country || "Not attributed"} /{" "}
                  {v.Environment || "Not specified"}
                </dd>
              </div>
              <div>
                <dt>Limitations</dt>
                <dd>
                  {v.Limitations ||
                    "See the original source; no new field result is inferred."}
                </dd>
              </div>
            </dl>
            {safeLink(v.URL) && (
              <a href={safeLink(v.URL)} target="_blank" rel="noreferrer">
                Read primary source
              </a>
            )}
            <JsonDetails title="Stored source record" value={v} />
          </article>
        ))}
        {!rows.length && !r.busy && (
          <Empty
            title="No matching evidence sources"
            text="Change the evidence filters or refresh the catalogue."
          />
        )}
      </div>
    </div>
  );
}

export function MethodMetadata({ method: m }: { method: Method }) {
  return (
    <div className="card padded">
      <h3>Research definition and dependencies</h3>
      <dl>
        {Object.entries({
          Type: m.Type,
          "Stable method ID": m.StableID,
          "Implementation status": m.ImplementationStatus,
          "Validation status": m.ValidationStatus,
          "Implementation file": m.ExecutionHandler,
          Family: m.Category,
          "Execution owners": m.Ownership?.join(", "),
          Platforms: m.Platforms?.join(", "),
          "Test modes": m.TestModes?.join(", "),
          "Required components": m.Dependencies?.join(", "),
          Environment: m.Environment,
          Privileges: m.Privileges,
          "Endpoint requirements": m.EndpointRequirements,
        }).map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v || "Not declared"}</dd>
          </div>
        ))}
      </dl>
      {!!m.Limitations?.length && (
        <details className="research-details" open>
          <summary>Known limitations</summary>
          <ul>
            {m.Limitations.map((v, i) => (
              <li key={i}>{v}</li>
            ))}
          </ul>
        </details>
      )}
      {!!m.ResearchVariantResults?.length && (
        <details className="research-details">
          <summary>Source-reported country results by research variant</summary>
          <p>
            These are the cited study's results. MedoDPI has no field
            measurement.
          </p>
          <table>
            <thead>
              <tr>
                <th>RESEARCH VARIANT</th>
                <th>COUNTRY RESULTS</th>
                <th>SOURCE / LIMITS</th>
              </tr>
            </thead>
            <tbody>
              {m.ResearchVariantResults.map((v, i) => (
                <tr key={i}>
                  <td>{v.Name}</td>
                  <td>
                    {Object.entries(v.CountryResults).map(
                      ([country, outcome]) => (
                        <div key={country}>
                          {country}: {outcome}
                        </div>
                      ),
                    )}
                  </td>
                  <td>
                    {v.SourceID}
                    <small>{v.Limitations}</small>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
      <p>
        <a href="/evidence">Browse research evidence</a> /{" "}
        <a href="/dependencies">Inspect shared dependencies</a>
      </p>
    </div>
  );
}
export function ProtocolMethodInspector({
  id,
  onError,
  onAnalyze,
}: {
  id: number;
  onError: (e: unknown) => void;
  onAnalyze: () => void;
}) {
  const r = useResource<Method | null>("/research/catalogue/" + id, [id], null),
    profiles = useResource<ParserProfile[]>("/parsers", [], []);
  const [mode, setMode] = useState("offline"),
    [selectedProfiles, setSelectedProfiles] = useState<string[]>([]),
    [trials, setTrials] = useState(20),
    [variant, setVariant] = useState(0),
    [transport, setTransport] = useState("udp"),
    [ipVersion, setIPVersion] = useState("ipv4"),
    [hostname, setHostname] = useState("example.test"),
    [padding, setPadding] = useState(0),
    [segmentSize, setSegmentSize] = useState(32),
    [customInput, setCustomInput] = useState(""),
    [inputEncoding, setInputEncoding] = useState("text"),
    [busy, setBusy] = useState(false),
    [cancelRequested, setCancelRequested] = useState(false),
    [result, setResult] = useState<Experiment | null>(null),
    [progress, setProgress] = useState<{
      Method?: number;
      Stage?: string;
      Trial?: number;
    } | null>(null);
  const abort = useRef<AbortController | null>(null);
  const check = useResource<Compatibility | null>(
    "/experiments/compatibility?method=" +
      id +
      "&mode=" +
      encodeURIComponent(mode),
    [id, mode],
    null,
  );
  const executionModes = [...new Set([...(r.value?.TestModes || []), "live"])];
  useEffect(() => {
    // Do not let the loading fallback (live) replace the offline default
    // before the method definition has arrived.
    if (!r.value) return;
    const registered = r.value.TestModes || [];
    if (mode !== "live" && !registered.includes(mode))
      setMode(registered[0] || "offline");
  }, [r.value?.ID]);
  useEffect(() => () => abort.current?.abort(), []);
  useEffect(() => {
    if (!busy) return;
    const stream = new EventSource(url("/events/experiments"));
    stream.addEventListener("update", (e) => {
      try {
        const v = JSON.parse((e as MessageEvent).data);
        if (v.Method === id) setProgress(v);
      } catch {}
    });
    return () => stream.close();
  }, [busy, id]);
  async function runWithMode(requestedMode = mode) {
    if ((requestedMode === mode && requestedMode !== "live" && !check.value?.Available) || check.busy || busy) return;
    const confirmed =
      (requestedMode !== "local-endpoint" && requestedMode !== "live") ||
      window.confirm(
        requestedMode === "live"
          ? "Run the method's controlled live adapter? It captures, analyzes and sends only to the app-owned test endpoint; it does not test public Direct/VPN censorship bypass."
          : "Run this experiment against a disposable local loopback test server? The application will generate traffic only to that private test endpoint.",
      );
    if (!confirmed) return;
    setBusy(true);
    setCancelRequested(false);
    setResult(null);
    setProgress(null);
    const controller = new AbortController();
    abort.current = controller;
    try {
      const config: Record<string, unknown> = {
        ...controlledLiveConfig,
        Method: id,
        Trials: trials,
        Variant: variant,
        Execution: requestedMode,
        Confirmed: requestedMode === "local-endpoint" || requestedMode === "live",
        Hostname: hostname,
        Padding: padding,
        SegmentSize: segmentSize,
        Transport: r.value?.Protocol === "DNS" ? transport : "",
        ...([48, 50].includes(id) ? { Protocol: ipVersion } : {}),
      };
      if (selectedProfiles.length)
        config.ParserProfiles = selectedProfiles.map((p) =>
          p.includes(".") ? p.slice(p.indexOf(".") + 1) : p,
        );
      if (customInput)
        config[inputEncoding === "base64" ? "InputBase64" : "Input"] =
          customInput;
      const value = await api<Experiment>(
        "/experiments/run",
        "POST",
        config,
        controller.signal,
      );
      if (!controller.signal.aborted) setResult(value);
    } catch (e) {
      if (!controller.signal.aborted) onError(e);
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  if (!r.value)
    return r.error ? (
      <Notice error>{r.error}</Notice>
    ) : (
      <Empty
        title="Loading method"
        text="Reading its authoritative catalogue definition."
      />
    );
  const m = r.value,
    primary =
      (id === 41 ? "RECOGNITION" : ["HTTP-STREAM", "HTTP", "DNS", "TLS", "QUIC"].find((p) =>
        m.Protocol.toUpperCase().startsWith(p),
      )) || m.Protocol.toUpperCase(),
    availableProfiles = profiles.value.filter((p) =>
      supportsProtocol(p, primary),
    );
  return (
    <div className="stack research-method">
      <div className="card method-hero">
        <Badge tone="teal">METHOD {String(m.ID).padStart(2, "0")}</Badge>
        <Badge>{m.Protocol}</Badge>
        <Badge>{m.Type}</Badge>
        <h2>{m.Name}</h2>
        <p>{m.Description}</p>
        <Notice>{m.Evidence}</Notice>
        <p className="micro">
          Implementation: {m.Status}. Live capability: {m.LiveStatus}.{" "}
          {m.Implementation}
        </p>
      </div>
      <MethodMetadata method={m} />
      {id === 42 && <QUICPathObservations />}
      <div className="two-col">
        <div className="card padded stack">
          <h3>Prerequisites and source</h3>
          <p>{m.Prerequisites}</p>
          <details className="source-details">
            <summary>Read research definition and references</summary>
            <div>
              {m.Source?.map((s, i) => (
                <p key={i}>{s}</p>
              ))}
              {m.References?.map((ref) => (
                <p key={ref.ID}>
                  <b>{ref.Title}</b>
                  <br />
                  {ref.Kind} / {ref.PublicationDate || "date unknown"}
                  <br />
                  {ref.Limitations}
                </p>
              ))}
            </div>
          </details>
          <Notice>
            Baseline bytes, candidate bytes, parser results and endpoint
            measurements are stored as distinct evidence. A field-effectiveness
            claim requires a separate authorized measurement.
          </Notice>
        </div>
        <div className="card padded stack">
          <h3>Protocol research run</h3>
          <LiveProfile />
          <label>
            Execution mode
            <select
              aria-label="Experiment execution mode"
              value={mode}
              disabled={busy}
              onChange={(e) => {
                setMode(e.target.value);
                setResult(null);
              }}
            >
              {[...new Set([mode, ...executionModes])].map((v) => (
                <option key={v} value={v}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <Notice>
            {mode === "local-endpoint" || mode === "live"
              ? "Uses a controlled application-owned endpoint. The live adapter captures or observes the exchange, analyzes the method input, sends the candidate, and records the endpoint response. It does not measure public censorship bypass."
              : "Offline parsing and models do not transmit the artifact. No endpoint acceptance or field effectiveness is inferred."}
          </Notice>
          {check.error && <Notice error>{check.error}</Notice>}
          {check.value && (
            <div className="research-compatibility">
              <Badge tone={check.value.Available ? "green" : "amber"}>
                {check.value.Available
                  ? "Dependencies available"
                  : "Run unavailable"}
              </Badge>
              {check.value.Missing?.map((v, i) => (
                <Notice error key={i}>
                  {v}
                </Notice>
              ))}
              <details className="research-details">
                <summary>
                  Dependencies for this mode (
                  {check.value.Dependencies?.length || 0})
                </summary>
                {check.value.Dependencies?.map((d) => (
                  <p key={d.ID}>
                    <b>{d.ID}</b> - {d.Available ? "available" : "unavailable"}.{" "}
                    {d.Reason || d.Description}
                  </p>
                ))}
              </details>
            </div>
          )}
          {!!availableProfiles.length && (
            <details className="research-details">
              <summary>
                Parser profiles (default: method's registered profiles)
              </summary>
              {availableProfiles.map((p) => (
                <label className="check" key={p.ID}>
                  <input
                    type="checkbox"
                    disabled={busy}
                    checked={selectedProfiles.includes(p.ID)}
                    onChange={(e) =>
                      setSelectedProfiles((v) =>
                        e.target.checked
                          ? [...v, p.ID]
                          : v.filter((id) => id !== p.ID),
                      )
                    }
                  />
                  <span>
                    {p.Name}
                    <small>
                      {p.Implementation} / {p.Version}
                      {p.Experimental ? " - experimental model" : ""}
                    </small>
                  </span>
                </label>
              ))}
            </details>
          )}
          <div className="two-col">
            <label>
              {mode === "local-endpoint"
                ? "Measured endpoint trials"
                : "Deterministic repetitions"}
              <input
                type="number"
                min="1"
                max="100"
                value={trials}
                disabled={busy}
                onChange={(e) => setTrials(Number(e.target.value))}
              />
            </label>
            <label>
              Method control / variant
              <select
                aria-label="Method control / variant"
                value={variant}
                disabled={busy}
                onChange={(e) => setVariant(Number(e.target.value))}
              >
                {(m.Variants || ["Default"]).map((v, i) => (
                  <option key={i} value={i}>
                    {i}: {v}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {m.Protocol === "DNS" && (
            <label>
              DNS transport
              <select
                aria-label="DNS transport"
                value={transport}
                disabled={busy}
                onChange={(e) => setTransport(e.target.value)}
              >
                <option value="udp">UDP</option>
                <option value="tcp">TCP with length framing</option>
              </select>
            </label>
          )}
          <details className="research-details">
            <summary>Protocol configuration and optional input</summary>
            <div className="stack">
              {[48, 50].includes(id) && (
                <label>
                  Specimen IP version
                  <select value={ipVersion} disabled={busy} onChange={(e) => setIPVersion(e.target.value)}>
                    <option value="ipv4">IPv4</option>
                    <option value="ipv6">IPv6</option>
                  </select>
                </label>
              )}
              <label>
                Test hostname
                <input
                  value={hostname}
                  disabled={busy}
                  maxLength={253}
                  onChange={(e) => setHostname(e.target.value)}
                />
              </label>
              <div className="two-col">
                <label>
                  ClientHello padding (bytes)
                  <input
                    type="number"
                    min={0}
                    max={60000}
                    value={padding}
                    disabled={busy}
                    onChange={(e) => setPadding(Number(e.target.value))}
                  />
                </label>
                <label>
                  TCP segment / write chunk size
                  <input
                    type="number"
                    min={1}
                    max={60000}
                    value={segmentSize}
                    disabled={busy}
                    onChange={(e) => setSegmentSize(Number(e.target.value))}
                  />
                </label>
              </div>
              <label>
                Optional custom input encoding
                <select
                  value={inputEncoding}
                  disabled={busy}
                  onChange={(e) => setInputEncoding(e.target.value)}
                >
                  <option value="text">Literal UTF-8 bytes</option>
                  <option value="base64">Base64 exact bytes</option>
                </select>
              </label>
              <label>
                Optional original artifact
                <textarea
                  className="research-input mono"
                  value={customInput}
                  disabled={busy}
                  onChange={(e) => setCustomInput(e.target.value)}
                  rows={4}
                  placeholder="Leave empty to use this method's generated artifact"
                />
              </label>
              <p className="micro">
                Custom bytes replace generated experimental input. Use Base64 or
                the parser workbench for exact binary and CRLF preservation.
              </p>
            </div>
          </details>
          <button
            className="primary full"
            disabled={
              busy ||
              check.busy ||
              (mode !== "live" && !check.value?.Available) ||
              trials < 1 ||
              trials > 100
            }
            onClick={() => runWithMode()}
          >
            {busy ? <Busy /> : <Play size={15} />}
            {mode === "local-endpoint"
              ? "Run controlled local endpoint test"
              : mode === "live"
                ? "LIVE — run method pipeline"
              : "Run offline protocol analysis"}
          </button>
          {mode !== "live" && (
            <button
              className="full"
              disabled={busy || check.busy}
              onClick={() => runWithMode("live")}
            >
              {busy ? <Busy /> : <Play size={15} />} LIVE
            </button>
          )}
          {busy && (
            <div role="status" className="stack">
              <LiveProgress method={id} />
              <p>
                {cancelRequested
                  ? "Cancellation requested; waiting for the experiment to finalize."
                  : `Experiment running${progress?.Stage ? ": " + progress.Stage : ""}${progress?.Trial ? " / trial " + progress.Trial : ""}`}
              </p>
              <button
                disabled={cancelRequested}
                onClick={async () => {
                  try {
                    await api("/experiments/cancel", "POST");
                    setCancelRequested(true);
                  } catch (e) {
                    onError(e);
                  }
                }}
              >
                STOP experiment
              </button>
            </div>
          )}
        </div>
      </div>
      {result && (
        <AdvancedExperimentResult
          result={result}
          onAnalyze={onAnalyze}
          onError={onError}
        />
      )}
    </div>
  );
}
function isReport(value: unknown): value is ParserReport {
  return (
    !!value &&
    typeof value === "object" &&
    Array.isArray((value as ParserReport).Results) &&
    Array.isArray((value as ParserReport).Differences)
  );
}
export function AdvancedExperimentResult({
  result: r,
  onAnalyze,
  onError,
}: {
  result: Experiment;
  onAnalyze: () => void;
  onError: (e: unknown) => void;
}) {
  async function inspect(artifact: ResearchArtifact) {
    try {
      const response = await fetch(
        url(
          "/experiments/runs/" +
            encodeURIComponent(r.ID) +
            "/artifacts/" +
            encodeURIComponent(artifact.Name),
        ),
      );
      if (!response.ok) throw Error("Capture artifact unavailable");
      await upload(new File([await response.blob()], artifact.Name));
      onAnalyze();
    } catch (e) {
      onError(e);
    }
  }
  return (
    <div className="card padded stack research-result">
      <div className="section-heading">
        <div>
          <h3>{r.Outcome.replaceAll("_", " ")}</h3>
          <p>
            {r.Name} / {new Date(r.Started).toLocaleString()}
          </p>
        </div>
        <button onClick={() => saveJSON("experiment-" + r.ID + ".json", r)}>
          <Download size={14} />
          Report
        </button>
      </div>
      <Notice>{r.Evidence}</Notice>
      <LiveReport result={r} onAnalyze={onAnalyze} onError={onError} />
      {r.Assessment && (
        <Notice>
          {r.Assessment.Outcome} — {r.Assessment.Level}: {r.Assessment.Detail}
        </Notice>
      )}
      {r.Error && <Notice error>{r.Error}</Notice>}
      <div className="three-col">
        <div className="metric-mini">
          <span>RECORDED TRIALS</span>
          <b>{r.Trials?.length || 0}</b>
        </div>
        <div className="metric-mini">
          <span>EVIDENCE CLASSIFICATION</span>
          <b>{r.Classification || r.Outcome}</b>
        </div>
        <div className="metric-mini">
          <span>OBSERVATION ENVIRONMENT</span>
          <b>{r.Environment || r.Execution}</b>
        </div>
      </div>
      <p className="micro">
        {r.Type} / {r.Platform} / {r.ObservationMode || "Path not measured"}
      </p>
      {r.Endpoint || r.BaselineEndpoint ? (
        <div className="two-col">
          <EndpointView
            title="Measured baseline endpoint"
            value={r.BaselineEndpoint}
          />
          <EndpointView
            title="Measured experimental endpoint"
            value={r.Endpoint}
          />
        </div>
      ) : (
        <Notice>
          Endpoint acceptance and application success were not measured in this
          offline run.
        </Notice>
      )}
      {isReport(r.Comparison) && <ComparisonView report={r.Comparison} />}
      {r.BaselineAnalysis !== undefined && (
        <details className="research-details">
          <summary>Unmodified baseline parser observations</summary>
          {isReport(r.BaselineAnalysis) ? (
            <ComparisonView report={r.BaselineAnalysis} />
          ) : (
            <pre className="json-view">
              {JSON.stringify(r.BaselineAnalysis, null, 2)}
            </pre>
          )}
        </details>
      )}
      <JsonDetails title="Complete protocol observations" value={r.Analysis} />
      <JsonDetails
        title="Method-specific measurements"
        value={r.MethodObservations}
      />
      {r.Migration && (
        <section className="research-migration">
          <h3>Measured QUIC migration</h3>
          <dl>
            {Object.entries({
              "Handshake completed": r.Migration.EndpointHandshakeCompleted,
              "Path validated": r.Migration.PathValidated,
              "Same connection continued": r.Migration.ConnectionContinuous,
              "Application continued": r.Migration.ApplicationContinuous,
            }).map(([label, value]) => (
              <div key={label}>
                <dt>{label}</dt>
                <dd>{String(value)}</dd>
              </div>
            ))}
          </dl>
          <Notice>{r.Migration.Evidence}</Notice>
          <JsonDetails
            title="Authenticated migration path events"
            value={r.Migration.Events}
          />
        </section>
      )}
      {!!r.Artifacts?.length && (
        <section>
          <h3>Original artifacts and reproducibility hashes</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>ARTIFACT</th>
                  <th>COVERAGE / FORMAT</th>
                  <th>SHA256</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {r.Artifacts.map((a) => (
                  <tr key={a.ID || a.Name}>
                    <td>
                      {a.Name}
                      <small>{bytes(a.Bytes)}</small>
                    </td>
                    <td>
                      {a.Coverage}
                      <small>{a.MediaType}</small>
                    </td>
                    <td>
                      <code className="research-hash">{a.SHA256}</code>
                    </td>
                    <td>
                      <div className="controls">
                        <a
                          className="button small"
                          href={url(
                            "/experiments/runs/" +
                              encodeURIComponent(r.ID) +
                              "/artifacts/" +
                              encodeURIComponent(a.Name),
                          )}
                          download={a.Name}
                        >
                          Download
                        </a>
                        {/\.pcap(ng)?$/i.test(a.Name) && (
                          <button className="small" onClick={() => inspect(a)}>
                            Inspect in analyzer
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
      {!!r.Stages?.length && (
        <details className="research-details">
          <summary>Recorded experiment lifecycle</summary>
          <table>
            <thead>
              <tr>
                <th>TIME</th>
                <th>STAGE</th>
                <th>RESULT</th>
              </tr>
            </thead>
            <tbody>
              {r.Stages.map((s, i) => (
                <tr key={i}>
                  <td>{new Date(s.At).toLocaleString()}</td>
                  <td>{s.Name}</td>
                  <td>
                    <Badge>{s.State}</Badge> {s.Detail}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      )}
      <JsonDetails title="Per-trial measured observations" value={r.Trials} />
    </div>
  );
}

export function QUICPathObservations() {
  const r = useResource<{
    Connections: {
      ID: string;
      CIDs: string[];
      LocalAddress: string;
      PeerAddress: string;
      LastSeen: string;
      PathValidated: boolean;
      Events: unknown[];
    }[];
    Coverage: string;
    Capability: { Status: string; Reason: string };
  } | null>("/research/quic/connections", [], null);
  return (
    <section className="card padded stack research-quic-paths">
      <div className="section-heading">
        <h3>Passive QUIC connection and path observations</h3>
        <button onClick={r.refresh}>
          <RefreshCw size={14} />
          Refresh observed paths
        </button>
      </div>
      {r.error && <Notice error>{r.error}</Notice>}
      {r.value && (
        <>
          <Notice>
            {r.value.Coverage}. Passive address changes do not prove endpoint
            path validation or application continuity.
          </Notice>
          <p>
            <Badge tone="amber">{r.value.Capability.Status}</Badge>{" "}
            {r.value.Capability.Reason}
          </p>
          {r.value.Connections.length ? (
            <table>
              <thead>
                <tr>
                  <th>CONNECTION ID</th>
                  <th>OBSERVED PATH</th>
                  <th>VALIDATION</th>
                  <th>EVENTS</th>
                </tr>
              </thead>
              <tbody>
                {r.value.Connections.map((c) => (
                  <tr key={c.ID}>
                    <td>
                      <code>{c.ID}</code>
                      <small>{c.CIDs.join(", ")}</small>
                    </td>
                    <td>
                      {c.LocalAddress}
                      <br />
                      {c.PeerAddress}
                    </td>
                    <td>
                      <Badge>
                        {c.PathValidated
                          ? "Reported by adapter"
                          : "UNVALIDATED"}
                      </Badge>
                    </td>
                    <td>
                      <JsonDetails
                        title={c.Events.length + " recorded events"}
                        value={c.Events}
                      />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <Empty
              title="No retained QUIC path observations"
              text="Open a capture containing QUIC long headers or capture traffic visible on the selected channel. This panel remains passive."
            />
          )}
        </>
      )}
    </section>
  );
}
