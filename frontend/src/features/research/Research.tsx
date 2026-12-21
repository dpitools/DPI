import { controlledLiveConfig, LiveProfile, LiveProgress, LiveReport, StopLiveButton } from "./LiveSession";
import { useState } from "react";
import {
  ArrowUpRight,
  FlaskConical,
  Play,
  Search,
  Download,
  FileText,
} from "lucide-react";
import { api, saveJSON, url, upload } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Badge, Busy, Empty, Notice, date } from "../../components/UI";
import {
  ProtocolMethodInspector,
  AdvancedExperimentResult,
  MethodMetadata,
} from "./ResearchTools";
import type { Method, Experiment, MethodCapability } from "../../types";
import { Method01Workspace } from "./Method01Workspace";
export function MethodRegistry({
  onSelect,
}: {
  onSelect: (id: number) => void;
}) {
  const r = useResource<Method[]>("/research/catalogue", [], []);
  const capabilityResource = useResource<MethodCapability[]>("/experiments/capabilities", [], []);
  const [query, setQuery] = useState(""),
    [role, setRole] = useState("all"),
    [protocol, setProtocol] = useState("all"),
    [category, setCategory] = useState("all"),
    [type, setType] = useState("all"),
    [mode, setMode] = useState("all");
  const values = (field: "Role" | "Protocol" | "Category" | "Type") =>
    [...new Set(r.value.map((m) => m[field]).filter(Boolean))].sort();
  const capabilityByID = new Map(capabilityResource.value.map((entry) => [entry.ID, entry]));
  const modes = [...new Set(capabilityResource.value.flatMap((m) => m.Modes.filter((entry) => entry.Available).map((entry) => entry.Mode)))].sort();
  const rows = r.value.filter(
    (m) =>
      (role === "all" || m.Role === role) &&
      (protocol === "all" || m.Protocol === protocol) &&
      (category === "all" || m.Category === category) &&
      (type === "all" || m.Type === type) &&
      (mode === "all" || capabilityByID.get(m.ID)?.Modes.some((entry) => entry.Mode === mode && entry.Available)) &&
      `${m.ID} ${m.Name} ${m.Description}`
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  return (
    <div className="stack">
      <Notice>
        The original 23 workbook entries retain their IDs and source
        definitions. Entries 24–54 add protocol-specific research. Methods
        55–57 add TCP urgent data, SYN-data and MSS research. Offline
        models, measured local endpoint behavior and field evidence remain
        separate.
      </Notice>
      <Notice>
        Live execution is method-specific. A controlled local endpoint test
        stays on this machine; it does not test Direct or VPN Internet traffic.
        Methods marked offline or simulation-only do not send live probes.
      </Notice>
      <div className="card">
        <div className="section-heading">
          <h3>
            Method registry <Badge>{r.value.length} research entries</Badge>
          </h3>
          <div className="search-input">
            <Search size={14} />
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search methods"
              aria-label="Search methods"
            />
          </div>
        </div>
        <div className="research-catalogue-filters">
          <label>
            Protocol
            <select
              aria-label="Filter methods by protocol"
              value={protocol}
              onChange={(e) => setProtocol(e.target.value)}
            >
              <option value="all">All protocols</option>
              {values("Protocol").map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
          <label>
            Research family
            <select
              aria-label="Filter methods by category"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
            >
              <option value="all">All categories</option>
              {values("Category").map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
          <label>
            Experiment type
            <select
              aria-label="Filter methods by type"
              value={type}
              onChange={(e) => setType(e.target.value)}
            >
              <option value="all">All types</option>
              {values("Type").map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
          <label>
            Execution role
            <select
              aria-label="Filter methods by role"
              value={role}
              onChange={(e) => setRole(e.target.value)}
            >
              <option value="all">All roles</option>
              {values("Role").map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
          <label>
            Test mode
            <select
              aria-label="Filter methods by mode"
              value={mode}
              onChange={(e) => setMode(e.target.value)}
            >
              <option value="all">All modes</option>
              {modes.map((p) => (
                <option key={p}>{p}</option>
              ))}
            </select>
          </label>
        </div>
        <p className="micro research-catalogue-count">
          {rows.length} matching entries. Availability is checked for the
          selected mode on each entry's page.
        </p>
        {r.error && <Notice error>{r.error}</Notice>}
        {capabilityResource.error && <Notice error>{capabilityResource.error}</Notice>}
        <div className="table-wrap">
          <table className="method-table">
            <thead>
              <tr>
                <th>ID</th>
                <th>RESEARCH ENTRY</th>
                <th>PROTOCOL / TYPE</th>
                <th>ROLE</th>
                <th>IMPLEMENTATION STATUS</th>
                <th>CONTROLLED RUN MODES</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((m) => (
                <tr
                  key={m.ID}
                  tabIndex={0}
                  onClick={() => onSelect(m.ID)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") onSelect(m.ID);
                  }}
                >
                  <td className="mono teal">{String(m.ID).padStart(2, "0")}</td>
                  <td>
                    <b>{m.Name}</b>
                    <small>{m.Description}</small>
                  </td>
                  <td>
                    <Badge>{m.Protocol}</Badge>
                    <small>{m.Type}</small>
                  </td>
                  <td>
                    <Badge tone={m.Role === "server" ? "purple" : "muted"}>
                      {m.Role}
                    </Badge>
                  </td>
                  <td>
                    <Badge tone="amber">
                      {m.ImplementationStatus || m.Status}
                    </Badge>
                    <small>{m.ValidationStatus}</small>
                    <small>{m.EvidenceLevel}</small>
                  </td>
                  <td>
                    <div className="controls">
                      {(capabilityByID.get(m.ID)?.Modes || []).map((entry) => <span key={entry.Mode} title={entry.Available ? `Supported variants: ${entry.SupportedVariants.map((i) => `${i}: ${capabilityByID.get(m.ID)?.Variants[i] || "Default"}`).join(", ")}. ${entry.EvidenceBoundary}` : (entry.Requirements.join("; ") || entry.EvidenceBoundary)}><Badge tone={entry.Available ? "green" : "muted"}>
                        {({"simulation":"MODEL", "offline":"OFFLINE", "local-endpoint":"LOOPBACK", "live":"CAPTURED LIVE", "browser-live":"BROWSER"} as Record<string, string>)[entry.Mode] || entry.Mode}: {entry.Available ? `${entry.SupportedVariants.length} variant${entry.SupportedVariants.length === 1 ? "" : "s"}` : "—"}
                      </Badge></span>)}
                    </div>
                    <small>{m.LiveStatus?.replaceAll("_", " ") || "Capability data loading"}</small>
                  </td>
                  <td>
                    <ArrowUpRight size={15} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!rows.length && !r.busy && !r.error && (
          <Empty
            title="No matching research entries"
            text="Change the catalogue filters or search text."
          />
        )}
      </div>
    </div>
  );
}
export function MethodInspector(props: {
  id: number;
  onError: (e: unknown) => void;
  onAnalyze: () => void;
}) {
  return props.id > 23 ? (
    <ProtocolMethodInspector key={props.id} {...props} />
  ) : (
    <LegacyMethodInspector key={props.id} {...props} />
  );
}
function LegacyMethodInspector({
  id,
  onError,
  onAnalyze,
}: {
  id: number;
  onError: (e: unknown) => void;
  onAnalyze: () => void;
}) {
  const r = useResource<Method | null>("/methods/" + id, [id], null),
    [profile, setProfile] = useState("permissive"),
    [trials, setTrials] = useState(20),
    [variant, setVariant] = useState(0),
    [busy, setBusy] = useState(false),
    [result, setResult] = useState<Experiment | null>(null);
  async function run(execution: "simulation" | "live" = "simulation") {
    if (execution === "live" && !window.confirm("Run this method against the application-owned Linux loopback laboratory? Only the owned endpoint is authorized by this profile.")) return;
    setBusy(true);
    try {
      setResult(
        await api<Experiment>("/experiments/run", "POST", {
          ...controlledLiveConfig,
          Method: id,
          Profile: profile,
          Trials: trials,
          Variant: variant,
          Execution: execution,
          Confirmed: execution === "live",
        }),
      );
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  if (!r.value)
    return r.error ? (
      <Notice error>{r.error}</Notice>
    ) : (
      <Empty title="Loading method" />
    );
  const m = r.value;
  if (m.ID === 1) return <div className="stack">
    <div className="card method-hero"><Badge tone="teal">METHOD 01</Badge><h2>{m.Name}</h2><p>{m.Description}</p><p>Client-side live profiles, passive TCP analysis and clearly labeled offline experiments.</p></div>
    <Method01Workspace onError={onError} onAnalyze={onAnalyze} />
    <details className="card padded"><summary>Method research metadata</summary><MethodMetadata method={m} /></details>
  </div>;
  return (
    <div className="stack">
      <div className="card method-hero">
        <Badge tone="teal">METHOD {String(m.ID).padStart(2, "0")}</Badge>
        <Badge tone={m.Role === "server" ? "purple" : "muted"}>
          {m.Role.toUpperCase()} EXECUTION
        </Badge>
        <h2>{m.Name}</h2>
        <p>{m.Description}</p>
        <Notice>
          {m.Evidence}. Live execution: {(m.LiveStatus || "UNDECLARED").replaceAll("_", " ")}.
          {m.ID === 1 &&
            " Dedicated client profiles A/B/C are available below with explicit destination allowlisting. Client observations do not prove DPI bypass."}
        </Notice>
      </div>
      <MethodMetadata method={m} />
      <div className="two-col">
        <div className="card padded">
          <h3>Prerequisites & ownership</h3>
          <p className="readable">{m.Prerequisites}</p>
          {m.Role === "server" && (
            <Notice>
              Requires a controlled server response path. A normal client cannot
              rewrite a remote server's SYN/ACK.
            </Notice>
          )}
          {m.ID === 12 && (
            <Notice>
              Adaptive selection uses matching recent simulated-profile results,
              never an individual forged packet or a global guaranteed strategy.
            </Notice>
          )}
          <details className="source-details">
            <summary>Read original workbook recipe</summary>
            <div>
              {m.Source.map((s, i) => (
                <p key={i}>{s}</p>
              ))}
            </div>
          </details>
        </div>
        <div className="card padded">
          <h3>Controlled model trial</h3>
          <LiveProfile />
          <Notice>
            This runs offline against simplified models. It transmits no packets
            and does not collect real endpoint observations.
          </Notice>
          <label>
            DPI profile
            <select
              value={profile}
              onChange={(e) => setProfile(e.target.value)}
            >
              <option value="permissive">Permissive observer</option>
              <option value="strict">Checksum + TTL model</option>
              <option value="last-arrival">Last-arrival overlap</option>
              <option value="packet-budget">
                Nine-packet budget hypothesis
              </option>
            </select>
          </label>
          <div className="two-col">
            <label>
              Deterministic repetitions
              <input
                type="number"
                min="1"
                max="100"
                value={trials}
                onChange={(e) => setTrials(Number(e.target.value))}
              />
            </label>
            <label>
              Method control / variant
              <select
                value={variant}
                onChange={(e) => setVariant(Number(e.target.value))}
              >
                {(m.Variants || ["Default"]).map((v, i) => (
                  <option value={i} key={i}>
                    {i}: {v}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <button className="primary full" disabled={busy} onClick={() => run()}>
            {busy ? <Busy /> : <Play size={15} />}Run offline model trial
          </button>
          <button className="full" disabled={busy} onClick={() => run("live")}>
            {busy ? <Busy /> : <Play size={15} />}LIVE
          </button>
          {busy && <><LiveProgress method={id} /><StopLiveButton onError={onError} /></>}
          <p className="micro">
            The live button runs the verified controlled adapter when one
            exists; methods requiring an unimplemented packet or server role
            return an explicit blocked result rather than a simulated pass.
          </p>
        </div>
      </div>
      {result && (
        <ExperimentResult
          result={result}
          onAnalyze={onAnalyze}
          onError={onError}
        />
      )}
    </div>
  );
}
export function ExperimentResult({
  result: r,
  onAnalyze,
  onError,
}: {
  result: Experiment;
  onAnalyze: () => void;
  onError: (e: unknown) => void;
}) {
  if (r.Method > 23)
    return (
      <AdvancedExperimentResult
        result={r}
        onAnalyze={onAnalyze}
        onError={onError}
      />
    );
  async function openFixture() {
    try {
      const response = await fetch(
        url("/experiments/" + r.ID + "/files/experiment.pcap"),
      );
      if (!response.ok) throw Error("Fixture archive unavailable");
      await upload(
        new File([await response.blob()], "method-" + r.Method + ".pcap"),
      );
      onAnalyze();
    } catch (e) {
      onError(e);
    }
  }
  return (
    <div className="card padded stack">
      <div className="section-heading">
        <div>
          <h3>{r.Outcome.replaceAll("_", " ")}</h3>
          <p>
            {r.Name} / {date(r.Started)}
          </p>
        </div>
        <div className="controls">
          <button onClick={() => saveJSON("experiment-" + r.ID + ".json", r)}>
            <Download size={14} />
            Report
          </button>
          {r.Files?.length > 0 && (
            <button onClick={openFixture}>
              <FileText size={14} />
              Inspect fixture
            </button>
          )}
        </div>
      </div>
      <Notice>{r.Evidence}</Notice>
      <LiveReport result={r} onAnalyze={onAnalyze} onError={onError} />
      {r.Assessment && (
        <Notice>
          {r.Assessment.Outcome} — {r.Assessment.Level}: {r.Assessment.Detail}
        </Notice>
      )}
      <div className="three-col">
        <div className="metric-mini">
          <span>MODEL REPETITIONS</span>
          <b>{r.Trials.length}</b>
        </div>
        <div className="metric-mini">
          <span>OBSERVER ACCEPTED</span>
          <b>{r.Inspector?.Accepted ?? "?"}</b>
        </div>
        <div className="metric-mini">
          <span>ENDPOINT MODEL ACCEPTED</span>
          <b>{r.EndpointModel?.Accepted ?? "?"}</b>
        </div>
      </div>
      {r.SelectedStrategy > 0 && (
        <Notice>
          Selected method {r.SelectedStrategy} from matching recent
          simulated-profile results. This is not live-path validation.
        </Notice>
      )}
      <details>
        <summary>Per-packet model decisions</summary>
        <pre className="json-view">
          {JSON.stringify(
            { Inspector: r.Inspector, EndpointModel: r.EndpointModel },
            null,
            2,
          )}
        </pre>
      </details>
      {!!r.Scenario && (
        <details>
          <summary>Scheduled trace and shared TCP state observations</summary>
          <pre className="json-view">{JSON.stringify(r.Scenario, null, 2)}</pre>
        </details>
      )}
    </div>
  );
}
export function ExperimentHistory({
  onError,
  onAnalyze,
}: {
  onError: (e: unknown) => void;
  onAnalyze: () => void;
}) {
  const r = useResource<Experiment[]>("/experiments", [], []),
    [selected, setSelected] = useState<Experiment | null>(null);
  return (
    <div className="stack">
      <div className="card">
        <div className="section-heading">
          <h3>Experiment history</h3>
          <button onClick={r.refresh}>Refresh</button>
        </div>
        {r.error && <Notice error>{r.error}</Notice>}
        {r.value.length ? (
          <table>
            <thead>
              <tr>
                <th>STARTED</th>
                <th>METHOD</th>
                <th>EXECUTION</th>
                <th>RESULT</th>
                <th>TRIALS</th>
              </tr>
            </thead>
            <tbody>
              {r.value.map((e) => (
                <tr key={e.ID} onClick={() => setSelected(e)}>
                  <td>{date(e.Started)}</td>
                  <td>
                    {e.Method}. {e.Name}
                  </td>
                  <td>
                    <Badge tone="amber">{e.Execution}</Badge>
                  </td>
                  <td>{e.Outcome}</td>
                  <td>{e.Trials.length}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <Empty
            title="No experiment records"
            text="Run an explicitly labeled model trial from a method's page to save its actual result and capture fixtures."
          />
        )}
      </div>
      {selected && (
        <ExperimentResult
          result={selected}
          onError={onError}
          onAnalyze={onAnalyze}
        />
      )}
    </div>
  );
}
