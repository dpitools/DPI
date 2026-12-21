import { StopLiveButton } from "./features/research/LiveSession";
import { useEffect, useRef, useState } from "react";
import {
  Activity,
  ArrowDownToLine,
  ArrowUpRight,
  BarChart3,
  BookOpen,
  Box,
  Braces,
  ChevronRight,
  Database,
  FileClock,
  FileText,
  FlaskConical,
  FolderOpen,
  Globe,
  HardDrive,
  Layers,
  LayoutDashboard,
  LockKeyhole,
  MonitorDot,
  Network,
  Pause,
  Play,
  Radio,
  RefreshCw,
  Search,
  Settings,
  Shield,
  Square,
  Sun,
  Moon,
  Terminal,
  Upload,
  Waypoints,
  Wifi,
  X,
  Check,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import {
  api,
  bootstrap,
  setChannel as setAPIChannel,
  upload,
  url,
  uploadKeyLog,
} from "./services/api";
import { useResource } from "./hooks/useResource";
import { subscribePolling } from "./services/polling";
import {
  Badge,
  Busy,
  Empty,
  Modal,
  Notice,
  bytes,
  date,
} from "./components/UI";
import { PacketWorkspace } from "./features/analyzer/PacketWorkspace";
import {
  Connections,
  ConnectionInspector,
  TCPStreamExplorer,
} from "./features/connections/Connections";
import {
  DNSAnalysis,
  ProtocolExplorer,
  QUICAnalysis,
  TLSAnalysis,
} from "./features/protocols/ProtocolViews";
import {
  MethodRegistry,
  MethodInspector,
  ExperimentHistory,
} from "./features/research/Research";
import {
  ParserWorkbench,
  EvidenceExplorer,
  DependencyExplorer,
} from "./features/research/ResearchTools";
import { BrowserLive } from "./features/research/BrowserLive";
import { VPNManager } from "./features/vpn/VPNManager";
import { LiveCaptureOverview, ResearchCenter } from "./features/navigation/Workspaces";
import type {
  Stats,
  Flow,
  Method,
  CaptureInterface,
  CaptureFile,
} from "./types";
const groups: { name: string; items: [string, string, LucideIcon][] }[] = [
  {
    name: "WORKBENCH",
    items: [
      ["dashboard", "Overview", LayoutDashboard],
      ["capture", "Live capture", Radio],
      ["analyzer", "Packet analyzer", Layers],
      ["connections", "Connections", Network],
      ["streams", "Follow TCP stream", Waypoints],
      ["protocols", "Protocol explorer", Box],
      ["dns", "DNS analysis", Globe],
      ["tls", "TLS inspector", LockKeyhole],
      ["quic", "QUIC analysis", Activity],
      ["statistics", "Network statistics", BarChart3],
      ["pcap-library", "Capture library", FolderOpen],
    ],
  },
  {
    name: "RESEARCH LAB",
    items: [
      ["browser-live", "Live browser + VPN", Globe],
      ["research", "Research center", FlaskConical],
      ["methods", "Method registry", BookOpen],
      ["parser-comparison", "Parser comparison", Braces],
      ["evidence", "Research evidence", FileText],
      ["dependencies", "Dependencies", Box],
      ["laboratory", "Laboratory", Network],
      ["emulator", "DPI emulator", Braces],
      ["experiments", "Experiment history", FileClock],
      ["reports", "Reports", FileText],
    ],
  },
  {
    name: "SYSTEM",
    items: [
      ["vpn", "VPN Manager", Shield],
      ["settings", "Settings", Settings],
    ],
  },
];
const emptyStats: Stats = {
  State: "idle",
  Error: "",
  FileID: "",
  Interface: "",
  Packets: 0,
  Bytes: 0,
  DecodeErrors: 0,
  DisplayEvicted: 0,
  PipelineDrops: 0,
  StorageFailures: 0,
  FlowEvictions: 0,
  BackendDrops: null,
  Started: "",
  Protocols: {},
  Retained: 0,
  Paused: false,
};
export default function App() {
  const [ready, setReady] = useState(false),
    [error, setError] = useState("");
  useEffect(() => {
    let disposed = false;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const connect = () => {
      bootstrap()
        .then(() => { if (!disposed) setReady(true); })
        .catch((e) => {
          if (disposed) return;
          setError(e instanceof Error ? e.message : String(e));
          retry = setTimeout(connect, 2000);
        });
    };
    connect();
    return () => { disposed = true; clearTimeout(retry); };
  }, []);
  return ready ? (
    <Application />
  ) : (
    <div className="boot">
      <div className="brand-symbol">
        <Activity size={28} />
      </div>
      <h1>MedoDPI</h1>
      <p>{error || "Starting your local analysis session..."}</p>
      {!error && <Busy />}
    </div>
  );
}
function streamID(segment: string | undefined) {
  if (!segment) return segment;
  try { return decodeURIComponent(segment); } catch { return segment; }
}

function Application() {
  const [path, setPath] = useState(
      location.pathname.replace(/^\//, "") || "dashboard",
    ),
    [channel, setChannelState] = useState("primary"),
    [stats, setStats] = useState<Stats>(emptyStats),
    [connected, setConnected] = useState(false),
    [revision, setRevision] = useState(0),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [captureOpen, setCaptureOpen] = useState(false),
    [theme, setTheme] = useState(
      localStorage.getItem("medodpi-theme") || "dark",
    );
  function setChannel(value: string) {
    setAPIChannel(value);
    setStats(emptyStats);
    setChannelState(value);
  }
  const previousStats = useRef<Stats>(emptyStats);
  const file = useRef<HTMLInputElement>(null),
    interfaces = useResource<CaptureInterface[]>("/system/interfaces", [], []),
    catalogue = useResource<Method[]>("/research/catalogue", [], []);
  const errorHandler = (e: unknown) =>
    setError(e instanceof Error ? e.message : String(e));
  function nav(p: string) {
    history.pushState({}, "", "/" + p);
    setPath(p);
    window.scrollTo({ top: 0 });
  }
  useEffect(() => {
    const f = () =>
      setPath(location.pathname.replace(/^\//, "") || "dashboard");
    window.addEventListener("popstate", f);
    return () => window.removeEventListener("popstate", f);
  }, []);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("medodpi-theme", theme);
  }, [theme]);
  useEffect(() => {
    previousStats.current = emptyStats;
    setConnected(false);
    setStats(emptyStats);
    setRevision((x) => x + 1);
    return subscribePolling<Stats>(url("/capture/status"), (v) => {
        setConnected(true);
        const old = previousStats.current;
        previousStats.current = v;
        setStats(v);
        if (
          old.Packets !== v.Packets ||
          old.State !== v.State ||
          old.FileID !== v.FileID ||
          old.Paused !== v.Paused
        ) {
          setRevision((x) => x + 1);
        }
    }, () => setConnected(false), 500);
  }, [channel]);
  async function act(action: string) {
    try {
      await api("/capture/" + action, "POST");
      setRevision((x) => x + 1);
    } catch (e) {
      errorHandler(e);
    }
  }
  async function open(f: File) {
    setBusy(true);
    try {
      await upload(f);
      setRevision((x) => x + 1);
      nav("analyzer");
    } catch (e) {
      errorHandler(e);
    } finally {
      setBusy(false);
    }
  }
  const base = path.split("/")[0],
    id = path.split("/")[1];
  const title =
    groups.flatMap((g) => g.items).find((i) => i[0] === base)?.[1] ||
    "Workspace";
  const analyzer = base === "analyzer";
  const research = [
    "research",
    "methods",
    "parser-comparison",
    "evidence",
    "dependencies",
    "laboratory",
    "emulator",
    "experiments",
  ].includes(base);
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a
          className="brand"
          href="/dashboard"
          onClick={(e) => {
            e.preventDefault();
            nav("dashboard");
          }}
        >
          <span className="brand-symbol">
            <Activity size={23} />
          </span>
          <span>
            <b>
              Medo<span>DPI</span>
            </b>
            <small>NETWORK INTELLIGENCE</small>
          </span>
        </a>
        <div className="workspace-label">
          <span className="status-dot" />
          Local workspace<Badge>LOCAL</Badge>
        </div>
        <nav>
          {groups.map((g) => (
            <div className="nav-group" key={g.name}>
              <div className="nav-heading">{g.name}</div>
              {g.items.map(([route, label, Icon]) => (
                <button
                  key={route}
                  className={base === route ? "nav-item active" : "nav-item"}
                  onClick={() => nav(route)}
                >
                  <Icon size={16} />
                  <span>{label}</span>
                  {route === "methods" ? (
                    <span className="nav-count">
                      {catalogue.value.length || "?"}
                    </span>
                  ) : base === route ? (
                    <ChevronRight size={13} />
                  ) : null}
                </button>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-foot">
          <span className="status-dot" />
          <div>
            <b>Go engine</b>
            <small>Localhost / no telemetry</small>
          </div>
          <Badge>v0.1</Badge>
        </div>
      </aside>
      <main className="main">
        <header className="topbar">
          <div className="breadcrumb">
            Workspace
            <ChevronRight size={13} />
            <b>{title}</b>
            {id && (
              <>
                <ChevronRight size={13} />
                <span>{id}</span>
              </>
            )}
          </div>
          <div className="controls">
            <StopLiveButton onError={(e) => setError(String(e instanceof Error ? e.message : e))} />
            <div
              className="channel-picker"
              title="User-assigned capture channels; verify the actual interface path"
            >
              {[
                ["primary", "Direct / primary"],
                ["inner", "Inner tunnel"],
                ["outer", "Outer transport"],
              ].map(([v, l]) => (
                <button
                  key={v}
                  className={channel === v ? "active" : ""}
                  onClick={() => setChannel(v)}
                >
                  {l}
                </button>
              ))}
            </div>
            <button
              className="icon"
              aria-label="Toggle light theme"
              onClick={() => setTheme((x) => (x === "dark" ? "light" : "dark"))}
            >
              {theme === "dark" ? <Sun size={17} /> : <Moon size={17} />}
            </button>
            <span className="local-label">
              <LockKeyhole size={12} />
              LOCAL ONLY
            </span>
          </div>
        </header>
        <div className="page">
          <div className="page-title">
            <div>
              <div className="eyebrow">
                {research ? "PACKET RESEARCH" : "NETWORK WORKSPACE"}
              </div>
              <h1>
                {title}
                {base === "capture" && (
                  <Badge tone={stats.State === "capturing" ? "green" : "muted"}>
                    {stats.State}
                  </Badge>
                )}
              </h1>
              <p>
                {research
                  ? "Reproducible experiments. Explicit evidence boundaries."
                  : "Observe the wire. Understand the connection."}
              </p>
            </div>
            <div className="controls">
              {busy && <Busy />}
              <button onClick={() => file.current?.click()}>
                <FolderOpen size={15} />
                Open capture
              </button>
              <button className="primary" onClick={() => setCaptureOpen(true)}>
                <Radio size={15} />
                New capture
              </button>
              <input
                ref={file}
                type="file"
                hidden
                accept=".pcap,.pcapng,.cap"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) open(f);
                  e.target.value = "";
                }}
              />
            </div>
          </div>
          {error && (
            <div className="toast" role="alert">
              <span>{error}</span>
              <button
                className="icon"
                onClick={() => setError("")}
                aria-label="Dismiss error"
              >
                <X size={15} />
              </button>
            </div>
          )}
          {stats.Error && <Notice error>{stats.Error}</Notice>}
          {stats.State === "capturing" && (
            <div className="capture-strip">
              <span className="status-dot pulse" />
              <b>PASSIVE CAPTURE ACTIVE</b>
              <span>
                {stats.Packets.toLocaleString()} packets / {bytes(stats.Bytes)}
              </span>
              <span className="grow" />
              <button
                className="small"
                onClick={() => act(stats.Paused ? "resume" : "pause")}
              >
                {stats.Paused ? <Play size={13} /> : <Pause size={13} />}{" "}
                {stats.Paused ? "Resume display" : "Pause display"}
              </button>
              <button
                className="small danger-button"
                onClick={() => act("stop")}
              >
                <Square size={12} />
                Stop
              </button>
            </div>
          )}
          {!groups.some((g) => g.items.some((i) => i[0] === base)) && (
            <Notice error>
              Page not found. Choose a workspace from the sidebar.
            </Notice>
          )}
          {base === "dashboard" && (
            <Dashboard
              stats={stats}
              revision={revision}
              channel={channel}
              nav={nav}
            />
          )}
          {base === "capture" && <div className="stack">
            <LiveCaptureOverview stats={stats} interfaces={interfaces.value} onConfigure={() => setCaptureOpen(true)} onAnalyze={() => nav("analyzer")} onStop={() => act("stop")} />
            {(stats.FileID || stats.Packets > 0) && <div className="stack">
              <h2>Captured packets preview</h2>
              <PacketWorkspace key={channel + stats.FileID} revision={revision} channel={channel} paused={stats.Paused} onFollow={(flow) => nav("streams/" + encodeURIComponent(flow))} onError={errorHandler} />
            </div>}
          </div>}
          {analyzer && (
            <PacketWorkspace
              key={channel + stats.FileID}
              revision={revision}
              channel={channel}
              paused={stats.Paused}
              onFollow={(flow) => nav("streams/" + encodeURIComponent(flow))}
              onError={errorHandler}
            />
          )}
          {base === "protocols" && (
            <ProtocolExplorer revision={revision} channel={channel} />
          )}
          {base === "dns" && (
            <DNSAnalysis key={channel + stats.FileID} revision={revision} channel={channel} />
          )}
          {base === "tls" && (
            <TLSAnalysis revision={revision} channel={channel} />
          )}
          {base === "quic" && (
            <QUICAnalysis revision={revision} channel={channel} />
          )}
          {base === "streams" && (
            <TCPStreamExplorer
              key={channel + stats.FileID}
              id={streamID(id)}
              revision={revision}
              channel={channel}
              onSelectStream={(flow) => nav("streams/" + encodeURIComponent(flow))}
              onSelectConnection={(flow) => nav("connections/" + encodeURIComponent(flow))}
            />
          )}
          {base === "connections" &&
            (id ? (
              <ConnectionInspector
                key={channel + id + stats.FileID}
                id={id}
                channel={channel}
                revision={revision}
              />
            ) : (
              <Connections
                revision={revision}
                channel={channel}
                onSelect={(id) => nav("connections/" + id)}
              />
            ))}
          {base === "statistics" && (
            <Dashboard
              stats={stats}
              revision={revision}
              channel={channel}
              nav={nav}
              statistics
            />
          )}
          {base === "pcap-library" && (
            <Library
              revision={revision}
              channel={channel}
              onError={errorHandler}
              onOpen={async (f) => {
                const resp = await fetch(url("/files/" + f.ID));
                if (!resp.ok) throw Error("Capture archive unavailable");
                await open(new File([await resp.blob()], f.Name));
              }}
            />
          )}
          {base === "research" && !id && <ResearchCenter methods={catalogue.value} onNavigate={nav} />}
          {(base === "methods" || base === "research" && !!id) &&
            (id ? (
              <MethodInspector
                key={id}
                id={Number(id)}
                onError={errorHandler}
                onAnalyze={() => {
                  setRevision((x) => x + 1);
                  nav("analyzer");
                }}
              />
            ) : (
              <MethodRegistry onSelect={(n) => nav("methods/" + n)} />
            ))}
          {base === "experiments" && (
            <ExperimentHistory
              onError={errorHandler}
              onAnalyze={() => {
                setRevision((x) => x + 1);
                nav("analyzer");
              }}
            />
          )}
          {base === "parser-comparison" && (
            <ParserWorkbench onError={errorHandler} />
          )}
          {base === "evidence" && <EvidenceExplorer />}
          {base === "dependencies" && <DependencyExplorer />}
          {base === "laboratory" && <Laboratory />}
          {base === "emulator" && (
            <Emulator onSelect={(n) => nav("methods/" + n)} />
          )}
          {base === "browser-live" && <BrowserLive onError={errorHandler} onAnalyze={() => nav("analyzer")} />}
          {base === "vpn" && (
            <VPNManager
              onError={errorHandler}
              onCapture={(c) => {
                setChannel(c);
                nav("capture");
                setCaptureOpen(true);
              }}
            />
          )}
          {base === "reports" && <Reports stats={stats} />}
          {base === "settings" && (
            <SettingsView
              theme={theme}
              setTheme={setTheme}
              onError={errorHandler}
            />
          )}
        </div>
        <footer className="statusbar">
          <span>
            <span
              className="status-dot"
              style={{
                background: connected ? "var(--accent)" : "var(--danger)",
              }}
            />
            {connected
              ? "Engine connected"
              : "Engine disconnected / reconnecting"}
          </span>
          <span>{stats.State.toUpperCase()}</span>
          <span>
            {stats.Retained.toLocaleString()} retained /{" "}
            {stats.Packets.toLocaleString()} processed
          </span>
          <span>{bytes(stats.Bytes)}</span>
          <span className="grow" />
          <span>Backend drops: {stats.BackendDrops ?? "unknown"}</span>
          <span>Display evictions: {stats.DisplayEvicted}</span>
          <span>Pipeline drops: {stats.PipelineDrops}</span>
          <span>Storage failures: {stats.StorageFailures}</span>
        </footer>
      </main>
      {captureOpen && (
        <CaptureDialog
          interfaces={interfaces.value}
          error={interfaces.error}
          onRefresh={interfaces.refresh}
          onClose={() => setCaptureOpen(false)}
          onError={errorHandler}
          onStarted={() => {
            setCaptureOpen(false);
            nav("capture");
          }}
        />
      )}
    </div>
  );
}
function CaptureDialog({
  interfaces,
  error,
  onRefresh,
  onClose,
  onError,
  onStarted,
}: {
  interfaces: CaptureInterface[];
  error: string;
  onRefresh: () => void;
  onClose: () => void;
  onError: (e: unknown) => void;
  onStarted: () => void;
}) {
  const [iface, setIface] = useState(
      interfaces.find((i) => i.CaptureSupported)?.ID || "",
    ),
    [filter, setFilter] = useState(""),
    [snap, setSnap] = useState(65535),
    [buffer, setBuffer] = useState(16),
    [duration, setDuration] = useState(0),
    [promisc, setPromisc] = useState(false),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!iface && interfaces.length)
      setIface(interfaces.find((i) => i.CaptureSupported)?.ID || "");
  }, [interfaces, iface]);
  async function start() {
    if (
      !window.confirm(
        "Start passive capture on the selected interface? Captures can contain sensitive traffic and remain on this computer.",
      )
    )
      return;
    setBusy(true);
    try {
      await api("/capture/start", "POST", {
        Interface: iface,
        Filter: filter,
        Snaplen: snap,
        BufferMB: buffer,
        Duration: duration,
        Promiscuous: promisc,
      });
      onStarted();
    } catch (e) {
      onError(e);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal title="New passive capture" onClose={onClose}>
      <Notice>
        Only traffic visible on the selected adapter is captured. A normal
        switched-LAN interface does not reveal every device's traffic.
      </Notice>
      {error && <Notice error>{error}</Notice>}
      <label>
        Capture interface
        <div className="controls">
          <select
            className="grow"
            value={iface}
            onChange={(e) => setIface(e.target.value)}
          >
            <option value="">
              {interfaces.length
                ? "Choose interface"
                : "Discovering interfaces..."}
            </option>
            {interfaces.map((i) => (
              <option key={i.ID} value={i.ID} disabled={!i.CaptureSupported}>
                {i.Name}
                {i.Addresses.length ? " ? " + i.Addresses.join(", ") : ""}
              </option>
            ))}
          </select>
          <button
            className="icon"
            title="Refresh interfaces"
            onClick={onRefresh}
          >
            <RefreshCw size={15} />
          </button>
        </div>
      </label>
      {interfaces.find((i) => i.ID === iface) && (
        <p className="micro">
          {interfaces.find((i) => i.ID === iface)?.Backend} ?{" "}
          {interfaces.find((i) => i.ID === iface)?.Permission}
        </p>
      )}
      <label>
        BPF capture filter
        <input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="tcp port 443 or host 8.8.8.8 or udp"
        />
      </label>
      <div className="three-col">
        <label>
          Snapshot length
          <input
            type="number"
            min={64}
            max={262144}
            value={snap}
            onChange={(e) => setSnap(Number(e.target.value))}
          />
        </label>
        <label>
          Buffer (MiB)
          <input
            type="number"
            min={1}
            max={256}
            value={buffer}
            onChange={(e) => setBuffer(Number(e.target.value))}
          />
        </label>
        <label>
          Duration (s; 0 = until stop)
          <input
            type="number"
            min={0}
            max={86400}
            value={duration}
            onChange={(e) => setDuration(Number(e.target.value))}
          />
        </label>
      </div>
      <label className="check">
        <input
          type="checkbox"
          checked={promisc}
          onChange={(e) => setPromisc(e.target.checked)}
        />
        Explicitly request promiscuous mode
      </label>
      <div className="modal-actions">
        <button onClick={onClose}>Cancel</button>
        <button className="primary" disabled={busy || !iface} onClick={start}>
          {busy ? <Busy /> : <Radio size={15} />}Start passive capture
        </button>
      </div>
    </Modal>
  );
}
function Dashboard({
  stats,
  revision,
  channel,
  nav,
  statistics = false,
}: {
  stats: Stats;
  revision: number;
  channel: string;
  nav: (s: string) => void;
  statistics?: boolean;
}) {
  const f = useResource<Flow[]>("/flows", [revision, channel], []),
    traffic = useResource<{ Time: number; Packets: number; Bytes: number }[]>(
      "/statistics/traffic",
      [revision, channel],
      [],
    );
  const protocols = Object.entries(stats.Protocols || {}).sort(
    (a, b) => b[1] - a[1],
  );
  const tcp = f.value.filter((f) => f.Transport === "TCP").length;
  const points = traffic.value;
  const max = Math.max(1, ...points.map((p) => p.Bytes));
  const poly = points
    .map(
      (p, i) =>
        `${points.length === 1 ? 0 : (i / (points.length - 1)) * 900},${145 - (p.Bytes / max) * 125}`,
    )
    .join(" ");
  return (
    <div className="stack">
      <div className="metrics">
        <Metric
          label="PACKETS OBSERVED"
          value={stats.Packets.toLocaleString()}
          icon={Layers}
          detail="From actual capture / imported file"
        />
        <Metric
          label="DATA PROCESSED"
          value={bytes(stats.Bytes)}
          icon={ArrowDownToLine}
          detail="Original frame lengths"
        />
        <Metric
          label="TCP CONVERSATIONS"
          value={String(tcp)}
          icon={Network}
          detail="Retained flow window"
        />
        <Metric
          label="PROTOCOLS IDENTIFIED"
          value={String(protocols.length)}
          icon={Box}
          detail="Native decoder observations"
        />
      </div>
      <div className="dashboard-grid">
        <div className="card chart-card">
          <div className="section-heading">
            <div>
              <h3>Traffic activity</h3>
              <p>Observed bytes per one-second bucket</p>
            </div>
            <Badge tone={stats.State === "capturing" ? "green" : "muted"}>
              {stats.State === "capturing" ? "LIVE" : "CAPTURE TIMELINE"}
            </Badge>
          </div>
          {points.length ? (
            <div className="chart">
              <div className="chart-top">{bytes(max)} / s</div>
              <svg
                viewBox="0 0 900 160"
                role="img"
                aria-label="Observed traffic bytes per second"
                preserveAspectRatio="none"
              >
                <defs>
                  <linearGradient id="trafficfill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#47d7ba" stopOpacity=".27" />
                    <stop offset="100%" stopColor="#47d7ba" stopOpacity="0" />
                  </linearGradient>
                </defs>
                {[20, 60, 100, 140].map((y) => (
                  <line
                    key={y}
                    x1="0"
                    x2="900"
                    y1={y}
                    y2={y}
                    stroke="var(--border)"
                    strokeDasharray="3 5"
                  />
                ))}
                <polygon
                  points={`0,160 ${poly} 900,160`}
                  fill="url(#trafficfill)"
                />
                <polyline
                  points={poly}
                  fill="none"
                  stroke="#47d7ba"
                  strokeWidth="2"
                  vectorEffect="non-scaling-stroke"
                />
              </svg>
              <div className="chart-axis">
                <span>
                  {new Date(points[0].Time * 1000).toLocaleTimeString()}
                </span>
                <span>
                  {new Date(
                    points[points.length - 1].Time * 1000,
                  ).toLocaleTimeString()}
                </span>
              </div>
            </div>
          ) : (
            <Empty
              title="Waiting for packet observations"
              text="This graph is populated only by real captured or imported packet timestamps."
            />
          )}
        </div>
        <div className="card protocol-card">
          <div className="section-heading">
            <h3>Protocol distribution</h3>
          </div>
          {protocols.length ? (
            <div className="protocol-bars">
              {protocols.slice(0, 7).map(([p, n], i) => (
                <div key={p}>
                  <div>
                    <span>
                      <i
                        style={{
                          background: [
                            "#45d9ba",
                            "#82a8ff",
                            "#bb98f5",
                            "#e9bc78",
                            "#68c0dd",
                            "#f58c9b",
                          ][i % 6],
                        }}
                      />
                      {p}
                    </span>
                    <b>
                      {n.toLocaleString()}{" "}
                      <small>
                        {((n / Math.max(stats.Packets, 1)) * 100).toFixed(1)}%
                      </small>
                    </b>
                  </div>
                  <div className="bar-track">
                    <div
                      style={{
                        width: (n / Math.max(stats.Packets, 1)) * 100 + "%",
                        background: [
                          "#45d9ba",
                          "#82a8ff",
                          "#bb98f5",
                          "#e9bc78",
                          "#68c0dd",
                          "#f58c9b",
                        ][i % 6],
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <Empty
              title="No protocols yet"
              text="No sample traffic is generated."
            />
          )}
        </div>
      </div>
      <div className="card">
        <div className="section-heading">
          <div>
            <h3>Recent conversations</h3>
            <p>Bidirectional flows inferred from visible packets</p>
          </div>
          <button className="text-button" onClick={() => nav("connections")}>
            View connections
            <ArrowUpRight size={14} />
          </button>
        </div>
        {f.value.length ? (
          <table>
            <thead>
              <tr>
                <th>CLIENT / SOURCE</th>
                <th>SERVER / DESTINATION</th>
                <th>PROTOCOLS</th>
                <th>STATE</th>
                <th>TRAFFIC</th>
              </tr>
            </thead>
            <tbody>
              {f.value.slice(0, 8).map((v) => (
                <tr key={v.ID} onClick={() => nav("connections/" + v.ID)}>
                  <td className="mono">{v.Client}</td>
                  <td className="mono">{v.Server}</td>
                  <td>{v.Protocols.join(", ")}</td>
                  <td>
                    <Badge>{v.State}</Badge>
                  </td>
                  <td>{bytes(v.Bytes)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <Empty
            title="Your network, under the microscope"
            text="Choose an interface for passive capture, or open an existing PCAP/PCAPNG file."
          />
        )}
      </div>
      {statistics && (
        <Notice>
          Protocol counters cover the processed capture. Conversation and stream
          views use bounded retention; evictions are reported. This is not a
          claim about all traffic on your network.
        </Notice>
      )}
      <div className="three-col info-cards">
        <div className="card">
          <Radio size={21} />
          <h3>Observe real traffic</h3>
          <p>
            Passive capture on a selected adapter. Your traffic stays local.
          </p>
          <button onClick={() => nav("capture")}>
            Live capture <ChevronRight size={13} />
          </button>
        </div>
        <div className="card">
          <FlaskConical size={21} />
          <h3>Explore the research catalogue</h3>
          <p>
            Original workbook recipes and protocol research with explicit model
            limits.
          </p>
          <button onClick={() => nav("methods")}>
            Method registry <ChevronRight size={13} />
          </button>
        </div>
        <div className="card">
          <Shield size={21} />
          <h3>Understand the traffic path</h3>
          <p>
            Inspect VPN processes, interfaces and route evidence separately.
          </p>
          <button onClick={() => nav("vpn")}>
            VPN Manager <ChevronRight size={13} />
          </button>
        </div>
      </div>
    </div>
  );
}
function Metric({
  label,
  value,
  icon: Icon,
  detail,
}: {
  label: string;
  value: string;
  icon: LucideIcon;
  detail: string;
}) {
  return (
    <div className="card metric">
      <div>
        <span>{label}</span>
        <Icon size={17} />
      </div>
      <strong>{value}</strong>
      <small>{detail}</small>
    </div>
  );
}
function Library({
  revision,
  channel,
  onError,
  onOpen,
}: {
  revision: number;
  channel: string;
  onError: (e: unknown) => void;
  onOpen: (f: CaptureFile) => Promise<void>;
}) {
  const r = useResource<CaptureFile[]>("/files", [revision, channel], []);
  return (
    <div className="card">
      <div className="section-heading">
        <div>
          <h3>Capture library</h3>
          <p>Complete packet archives stay on disk, outside SQLite.</p>
        </div>
        <button onClick={r.refresh}>
          <RefreshCw size={14} />
          Refresh
        </button>
      </div>
      {r.error && <Notice error>{r.error}</Notice>}
      {r.value.length ? (
        <table>
          <thead>
            <tr>
              <th>CAPTURE</th>
              <th>SOURCE</th>
              <th>CREATED</th>
              <th>SIZE</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {r.value.map((f) => (
              <tr key={f.ID}>
                <td className="mono">{f.Name}</td>
                <td>
                  <Badge>{f.Kind}</Badge>
                </td>
                <td>{date(f.Created)}</td>
                <td>{bytes(f.Size)}</td>
                <td>
                  <div className="controls">
                    <button onClick={() => onOpen(f).catch(onError)}>
                      Open
                    </button>
                    <a
                      className="button"
                      href={url("/files/" + f.ID)}
                      onClick={(e) => {
                        if (
                          !window.confirm(
                            "Export this capture? It may contain sensitive traffic.",
                          )
                        )
                          e.preventDefault();
                      }}
                    >
                      Download
                    </a>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <Empty title="No capture archives" />
      )}
    </div>
  );
}
function Laboratory() {
  const r = useResource<any>("/laboratory/status", [], null);
  return (
    <div className="stack">
      <div className="card padded">
        <div className="section-heading">
          <h3>Isolated Linux laboratory</h3>
          <button onClick={r.refresh}>
            <RefreshCw size={14} />
            Verify status
          </button>
        </div>
        <div className="topology">
          <div>
            <MonitorDot />
            <b>CLIENT</b>
            <code>10.10.1.2 / c0</code>
          </div>
          <span>?</span>
          <div>
            <Network />
            <b>DPI / ROUTER</b>
            <code>10.10.1.1 / m0</code>
            <code>10.10.2.1 / m1</code>
          </div>
          <span>?</span>
          <div>
            <HardDrive />
            <b>SERVER</b>
            <code>10.10.2.2 / s0</code>
          </div>
        </div>
        {r.value && (
          <Notice error={!r.value.Available}>{r.value.Reason}</Notice>
        )}
        <p>
          Namespaces use the <code>mdpi-</code> prefix to avoid replacing
          existing resources. No host routes, NAT or internet-facing links are
          configured.
        </p>
        <h3>Linux network namespaces — provision with the separate helper on Ubuntu</h3>
        <pre className="terminal">
          sudo bash lab/setup.sh{"\n"}sudo bash lab/verify.sh{"\n"}# Stop lab
          agents before cleanup{"\n"}sudo bash lab/cleanup.sh
        </pre>
        <Notice>
          Do not run the browser service as root. Active method interception and
          server-response transformations still require Linux runtime
          validation. The API refuses unverified active experiments.
        </Notice>
      </div>
    </div>
  );
}
function Emulator({ onSelect }: { onSelect: (n: number) => void }) {
  const r = useResource<any[]>("/emulator/profiles", [], []),
    negative = useResource<any[]>("/negative-tests", [], []);
  return (
    <div className="stack">
      <Notice>
        These are configurable synthetic models. They do not reproduce a
        specific ISP or commercial DPI appliance.
      </Notice>
      <div className="two-col">
        {r.value.map((p) => (
          <div className="card padded" key={p.ID}>
            <Badge tone="purple">SIMULATED</Badge>
            <h3>{p.Name}</h3>
            <p>{p.Evidence}</p>
            <button onClick={() => onSelect(3)}>
              Compare with a checksum fixture
              <ArrowUpRight size={13} />
            </button>
          </div>
        ))}
      </div>
      <div className="card padded">
        <h3>Separate protocol-conformance tests</h3>
        <table>
          <thead>
            <tr>
              <th>CLAIM</th>
              <th>STATUS</th>
              <th>OBSERVATION</th>
            </tr>
          </thead>
          <tbody>
            {negative.value.map((n) => (
              <tr key={n.Name}>
                <td>{n.Name}</td>
                <td>
                  <Badge tone="amber">{n.Status}</Badge>
                </td>
                <td>
                  {n.Observation ||
                    "0xFFFFFFFF is newer than 0xFFFFFFFE: stale = " +
                      n.ObservedStale}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
function Reports({ stats }: { stats: Stats }) {
  return (
    <div className="stack">
      <Notice>
        Reports contain real capture metadata, inferred flow state, and
        explicitly labeled experiment models. Exports may contain sensitive
        network information.
      </Notice>
      <div className="two-col">
        {["json", "csv"].map((format) => (
          <div className="card padded" key={format}>
            <FileText size={28} className="teal" />
            <h3>{format.toUpperCase()} analysis report</h3>
            <p>
              {format === "json"
                ? "Capture counters, retained connections and stored experiment results."
                : "Retained connection metadata in a portable spreadsheet format."}
            </p>
            <a
              className="button primary"
              href={url("/reports/export?format=" + format)}
              onClick={(e) => {
                if (
                  !window.confirm(
                    "Export this local network report? It may contain sensitive destination information.",
                  )
                )
                  e.preventDefault();
              }}
            >
              Export {format.toUpperCase()}
            </a>
          </div>
        ))}
      </div>
    </div>
  );
}
function SettingsView({
  theme,
  setTheme,
  onError,
}: {
  theme: string;
  setTheme: (v: string) => void;
  onError: (e: unknown) => void;
}) {
  const r = useResource<any>("/system/capabilities", [], null);
  return (
    <div className="stack">
      <div className="card padded">
        <h3>Appearance</h3>
        <label>
          Color theme
          <select
            value={theme}
            onChange={(e) => {
              setTheme(e.target.value);
              api("/settings", "POST", { theme: e.target.value }).catch(
                onError,
              );
            }}
          >
            <option value="dark">Dark engineering workspace</option>
            <option value="light">Light</option>
          </select>
        </label>
      </div>
      <div className="card padded">
        <h3>Optional TLS key-log workflow</h3>
        <p>
          Import a key log you obtained from your own application. A protected
          local copy is used only by optional TShark dissection. Captures and
          key logs are never automatically uploaded.
        </p>
        <label>
          User-provided NSS / browser key log
          <input
            type="file"
            accept=".keys,.log,.txt"
            onChange={async (e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (!f) return;
              if (
                !window.confirm(
                  "Import this sensitive TLS key log into protected local storage? It may decrypt compatible captured sessions.",
                )
              )
                return;
              try {
                await uploadKeyLog(f);
              } catch (error) {
                onError(error);
              }
            }}
          />
        </label>
        <Notice>
          Compatible session keys are required. ECH, missing handshake data and
          unsupported cipher workflows can still limit visibility. Arbitrary
          encrypted traffic is not automatically decrypted.
        </Notice>
      </div>
      <div className="card padded">
        <h3>Engine & capability observations</h3>
        {r.value && (
          <dl>
            {Object.entries(r.value).map(([k, v]) => (
              <div key={k}>
                <dt>{k}</dt>
                <dd>{typeof v === "object" ? JSON.stringify(v) : String(v)}</dd>
              </div>
            ))}
          </dl>
        )}
        <Notice>
          Missing dependencies are reported explicitly. No traffic, profiles or
          TLS keys are automatically uploaded.
        </Notice>
      </div>
    </div>
  );
}
