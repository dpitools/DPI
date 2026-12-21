import { BookOpen, Braces, FileClock, FlaskConical, Globe, Layers, Radio, Square } from "lucide-react";
import { Badge, Empty, bytes, date } from "../../components/UI";
import type { CaptureInterface, Method, Stats } from "../../types";

export function ResearchCenter({ methods, onNavigate }: {
  methods: Method[];
  onNavigate: (path: string) => void;
}) {
  const tools = [
    { path: "methods", title: "Choose a method", description: `Browse ${methods.length || 57} registered methods, compare their prerequisites, and open a controlled experiment.`, action: "Open method registry", Icon: BookOpen },
    { path: "browser-live", title: "Test browser traffic", description: "Configure a browser or Firefox proxy session, select the traffic path, and monitor the active experiment.", action: "Open browser testing", Icon: Globe },
    { path: "parser-comparison", title: "Compare parser interpretations", description: "Give different protocol parsers the same input and inspect where their interpretations differ.", action: "Open parser comparison", Icon: Braces },
    { path: "experiments", title: "Review experiment history", description: "Reopen saved results, inspect evidence, and export reports from completed or cancelled experiments.", action: "Open experiment history", Icon: FileClock },
    { path: "evidence", title: "Assess research evidence", description: "Review observations and their limits before drawing conclusions about endpoint delivery or filtering.", action: "Open research evidence", Icon: FlaskConical },
    { path: "dependencies", title: "Check experiment requirements", description: "Inspect available protocol tools, capture support, and dependencies before starting a test.", action: "Open dependencies", Icon: Layers },
  ];
  return <section className="stack" aria-label="Research workflows">
    <div className="card padded">
      <h2>Plan a research experiment</h2>
      <p>Choose a workflow below. The method registry contains the individual recipes; this workspace connects the tools used to prepare, run, and review them.</p>
      <div className="controls"><Badge>{methods.length || 57} registered methods</Badge><Badge>Saved evidence stays local</Badge></div>
    </div>
    <div className="three-col info-cards">{tools.map(({ path, title, description, action, Icon }) => <article key={path} className="card">
      <Icon size={21} /><h3>{title}</h3><p>{description}</p>
      <button onClick={() => onNavigate(path)}>{action}</button>
    </article>)}</div>
  </section>;
}

export function LiveCaptureOverview({ stats, interfaces, onConfigure, onAnalyze, onStop }: {
  stats: Stats;
  interfaces: CaptureInterface[];
  onConfigure: () => void;
  onAnalyze: () => void;
  onStop: () => void;
}) {
  const active = stats.State === "capturing";
  return <section className="stack" aria-label="Live capture controls">
    <div className="card padded stack">
      <div>
        <h2>Capture setup and status</h2>
        <p>Select a network interface and capture limits here. Open Packet analyzer to filter packets, decode headers, and follow streams.</p>
      </div>
      <table aria-label="Current capture status"><tbody>
        <tr><th>State</th><td><Badge>{stats.State.toUpperCase()}</Badge></td></tr>
        <tr><th>Interface</th><td>{stats.Interface || "No interface selected"}</td></tr>
        <tr><th>Captured packets</th><td>{stats.Packets.toLocaleString()}</td></tr>
        <tr><th>Captured bytes</th><td>{bytes(stats.Bytes)}</td></tr>
        <tr><th>Started</th><td>{stats.Started && !stats.Started.startsWith("0001-") ? date(stats.Started) : "Not started"}</td></tr>
      </tbody></table>
      <div className="controls">
        <button className="primary" disabled={active} onClick={onConfigure}><Radio size={15} />Configure passive capture</button>
        <button disabled={!active} onClick={onStop}><Square size={14} />Stop passive capture</button>
        <button onClick={onAnalyze}><Layers size={15} />Open packet analyzer</button>
      </div>
    </div>
    {!active && stats.Packets === 0 && <div className="card"><Empty title="No live capture running" text="Configure passive capture to choose an interface and begin recording. Opening this workspace does not start capture." /></div>}
    <div className="card">
      <div className="section-heading"><h3>Available capture interfaces</h3><Badge>{interfaces.filter(item => item.CaptureSupported).length} capture capable</Badge></div>
      {interfaces.length > 0 ? <div className="table-wrap"><table aria-label="Available capture interfaces"><thead><tr><th>Interface</th><th>Addresses</th><th>Capture support</th></tr></thead><tbody>
        {interfaces.map(item => <tr key={item.ID}><td><b>{item.Name || item.ID}</b><small>{item.Description}</small></td><td>{item.Addresses?.join(", ") || "No address reported"}</td><td>{item.CaptureSupported ? "Available" : item.Permission || "Unavailable"}</td></tr>)}
      </tbody></table></div> : <Empty title="No interfaces reported" text="Use New capture to refresh discovery and inspect capture permission errors." />}
    </div>
  </section>;
}
