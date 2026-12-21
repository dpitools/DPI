import { useEffect, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  ArrowDown,
  ArrowUp,
  ChevronLeft,
  ChevronRight,
  Copy,
  Filter,
  Flag,
  GripHorizontal,
  Search,
  Waypoints,
} from "lucide-react";
import { api, url } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Badge, Empty, Notice, Modal } from "../../components/UI";
import type { Packet, Detail, Field } from "../../types";
export function PacketWorkspace({
  revision,
  channel,
  baseFilter = "",
  paused = false,
  onFollow,
  onError,
}: {
  revision: number;
  channel: string;
  baseFilter?: string;
  paused?: boolean;
  onFollow: (id: string) => void;
  onError: (e: unknown) => void;
}) {
  const [backend, setBackend] = useState("native"),
    [extended, setExtended] = useState<unknown>(null),
    [extendedBusy, setExtendedBusy] = useState(false);
  const [query, setQuery] = useState(baseFilter),
    [applied, setApplied] = useState(baseFilter),
    [offset, setOffset] = useState(0),
    [selected, setSelected] = useState<Packet | null>(null),
    [detail, setDetail] = useState<Detail | null>(null),
    [range, setRange] = useState([0, 0]),
    [marked, setMarked] = useState<Set<number>>(new Set()),
    [ascending, setAscending] = useState(true),
    [height, setHeight] = useState(53);
  const parent = useRef<HTMLDivElement>(null),
    workspace = useRef<HTMLDivElement>(null),
    selectionRequest = useRef<AbortController | null>(null);
  const [displayRevision, setDisplayRevision] = useState(revision);
  useEffect(() => {
    if (!paused) setDisplayRevision(revision);
  }, [revision, paused]);
  useEffect(() => {
    setQuery(baseFilter);
    setApplied(baseFilter);
    setOffset(0);
    setSelected(null);
    setDetail(null);
  }, [baseFilter, channel]);
  const data = useResource<{
    Packets: Packet[];
    Matching: number;
    Retained: number;
  }>(
    "/packets?limit=2000&offset=" +
      offset +
      "&filter=" +
      encodeURIComponent(applied) +
      "&backend=" +
      backend + "&order=" + (ascending ? "asc" : "desc"),
    [displayRevision, channel],
    { Packets: [], Matching: 0, Retained: 0 },
  );
  const rows = data.value.Packets;
  useEffect(() => {
    if (!data.busy && !data.error && offset >= data.value.Matching && offset > 0) {
      setOffset(Math.max(0, Math.ceil(data.value.Matching / 2000) - 1) * 2000);
    }
  }, [data.busy, data.error, data.value.Matching, offset]);
  const dragCleanup = useRef<() => void>(() => {});
  useEffect(() => () => dragCleanup.current(), []);
  const v = useVirtualizer({
    count: rows.length,
    getScrollElement: () => parent.current,
    estimateSize: () => 30,
    overscan: 18,
  });
  useEffect(() => {
    setExtended(null);
    setExtendedBusy(false);
    if (!selected) {
      setDetail(null);
      return;
    }
    let alive = true;
    const controller = new AbortController();
    selectionRequest.current = controller;
    setDetail(null);
    setRange([0, 0]);
    api<Detail>("/packets/" + selected.Number, "GET", undefined, controller.signal)
      .then((x) => {
        if (alive) {
          setDetail(x);
          setRange([0, 0]);
        }
      })
      .catch((e) => {
        if (alive) {
          setDetail(null);
          onError(e);
        }
      });
    return () => {
      alive = false;
      controller.abort();
    };
  }, [selected, channel]);
  const apply = () => {
    setOffset(0);
    setApplied(query.trim());
    data.refresh();
  };
  function drag(e: React.PointerEvent) {
    e.preventDefault();
    dragCleanup.current();
    const move = (v: PointerEvent) => {
      const b = workspace.current?.getBoundingClientRect();
      if (b)
        setHeight(
          Math.max(25, Math.min(78, ((v.clientY - b.top) / b.height) * 100)),
        );
    };
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
    };
    dragCleanup.current = stop;
    window.addEventListener("pointercancel", stop);
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
  }
  return (
    <section
      className="workspace card"
      ref={workspace}
      style={{ gridTemplateRows: `auto ${height}% 8px minmax(120px,1fr)` }}
    >
      <div className="filterbar">
        <Filter size={15} />
        <input
          aria-label="Display filter"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") apply();
          }}
          placeholder="Display filter: tcp.port == 443 and tls"
        />
        <select
          className="small"
          value={backend}
          aria-label="Display filter backend"
          onChange={(e) => {
            setBackend(e.target.value);
            setOffset(0);
          }}
        >
          <option value="native">Native live filter</option>
          <option value="tshark">TShark archive filter</option>
        </select>
        <button className="small primary" onClick={apply}>
          Apply
        </button>
        <span className="subtle">
          {data.value.Matching.toLocaleString()} matching
        </span>
      </div>
      <div className="packet-upper">
        {data.error && <Notice error>{data.error}</Notice>}
        <div className="packet-head">
          <button onClick={() => { setAscending((x) => !x); setOffset(0); }}>
            No. {ascending ? <ArrowUp size={10} /> : <ArrowDown size={10} />}
          </button>
          <span>TIME</span>
          <span>SOURCE</span>
          <span>DESTINATION</span>
          <span>PROTOCOL</span>
          <span>LENGTH</span>
          <span>INFORMATION</span>
        </div>
        <div
          className="packet-scroll"
          ref={parent}
          role="table"
          aria-label="Captured packets"
        >
          {rows.length === 0 ? (
            <Empty />
          ) : (
            <div
              style={{
                height: v.getTotalSize(),
                position: "relative",
                minWidth: 930,
              }}
            >
              {v.getVirtualItems().map((vi) => {
                const p = rows[vi.index];
                return (
                  <div
                    key={p.Number}
                    role="row"
                    tabIndex={0}
                    aria-selected={p.Number === selected?.Number}
                    className={
                      "packet-row " +
                      (p.Number === selected?.Number ? "selected " : "") +
                      (marked.has(p.Number) ? "marked " : "")
                    }
                    style={{
                      position: "absolute",
                      transform: `translateY(${vi.start}px)`,
                      width: "100%",
                      height: 30,
                    }}
                    onClick={() => setSelected(p)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") setSelected(p);
                    }}
                  >
                    <span>
                      {marked.has(p.Number) ? "* " : ""}
                      {p.Number}
                    </span>
                    <span>
                      {new Date(p.Timestamp).toLocaleTimeString("en-GB", {
                        hour12: false,
                      })}
                      .{String(new Date(p.Timestamp).getMilliseconds()).padStart(3, "0")}
                    </span>
                    <span title={p.Source}>{p.Source}</span>
                    <span title={p.Destination}>{p.Destination}</span>
                    <span>
                      <b className={"protocol p-" + p.Protocol.toLowerCase()}>
                        {p.Protocol}
                      </b>
                    </span>
                    <span>{p.Length}</span>
                    <span title={p.Info}>
                      {p.Analysis.length ? "* " : ""}
                      {p.Info}
                    </span>
                  </div>
                );
              })}
            </div>
          )}
        </div>
        <footer className="pager">
          <span>
            Retained observation window: {data.value.Retained.toLocaleString()}{" "}
            packets
          </span>
          <div>
            {marked.size > 0 && (
              <a
                className="button small"
                href={url(
                  "/packets/export?format=pcapng&ids=" + [...marked].join(","),
                )}
                onClick={(e) => {
                  if (
                    !window.confirm(
                      "Export marked packets? They may contain sensitive data.",
                    )
                  )
                    e.preventDefault();
                }}
              >
                Export marked ({marked.size})
              </a>
            )}
            <a
              className="button small"
              href={url(
                "/packets/export?format=pcapng&filter=" +
                  encodeURIComponent(backend === "native" ? applied : ""),
              )}
              onClick={(e) => {
                if (backend !== "native") {
                  e.preventDefault();
                  onError(
                    Error(
                      "Mark packets from a TShark-filtered view to export an exact selection.",
                    ),
                  );
                  return;
                }
                if (
                  !window.confirm("Export matching retained packets as PCAPNG?")
                )
                  e.preventDefault();
              }}
            >
              Export retained
            </a>
            <button
              className="icon"
              disabled={offset === 0}
              onClick={() => setOffset((x) => Math.max(0, x - 2000))}
            >
              <ChevronLeft size={15} />
            </button>
            <span>
              {data.value.Matching ? offset + 1 : 0} - {Math.min(offset + 2000, data.value.Matching)}
            </span>
            <button
              className="icon"
              disabled={offset + 2000 >= data.value.Matching}
              onClick={() => setOffset((x) => x + 2000)}
            >
              <ChevronRight size={15} />
            </button>
          </div>
        </footer>
      </div>
      <div
        className="resize-handle"
        onPointerDown={drag}
        title="Drag to resize panels"
      >
        <GripHorizontal size={14} />
      </div>
      <div className="packet-lower">
        <div className="details-pane">
          <div className="panel-title">
            <span>PROTOCOL DETAILS</span>
            <button
              className="small"
              disabled={!detail || extendedBusy}
              onClick={async () => {
                const controller = selectionRequest.current;
                if (!detail || !controller || controller.signal.aborted) return;
                setExtendedBusy(true);
                try {
                  const value = await api(
                    "/packets/" + detail.Packet.Number + "/dissection",
                    "GET", undefined, controller.signal,
                  );
                  if (!controller.signal.aborted) setExtended(value);
                } catch (e) {
                  if (!controller.signal.aborted) onError(e);
                } finally {
                  if (!controller.signal.aborted) setExtendedBusy(false);
                }
              }}
            >
              TShark details
            </button>
            {selected && (
              <div>
                <button
                  className="icon"
                  title="Mark packet"
                  onClick={() =>
                    setMarked((x) => {
                      const n = new Set(x);
                      n.has(selected.Number)
                        ? n.delete(selected.Number)
                        : n.add(selected.Number);
                      return n;
                    })
                  }
                >
                  <Flag size={13} />
                </button>
                <button
                  className="icon"
                  title="Follow TCP stream"
                  disabled={!selected.FlowID}
                  onClick={() => onFollow(selected.FlowID)}
                >
                  <Waypoints size={14} />
                </button>
              </div>
            )}
          </div>
          {!detail ? (
            <Empty
              title="Select a packet"
              text="Inspect the fields actually observed on the wire."
            />
          ) : (
            <>
              <div className="tree">
                {detail.Fields.map((f, i) => (
                  <Tree key={i} field={f} onSelect={setRange} depth={0} />
                ))}
              </div>
              {[...detail.Packet.Warnings, ...detail.Packet.Analysis].map(
                (w, i) => (
                  <div className="packet-warning" key={i}>
                    {w}
                  </div>
                ),
              )}
            </>
          )}
        </div>
        <div className="hex-pane">
          <div className="panel-title">
            <span>
              PACKET BYTES <i>HEX / ASCII</i>
            </span>
            <button
              className="icon"
              title="Copy packet hex"
              disabled={!detail}
              onClick={() =>
                navigator.clipboard
                  .writeText(
                    detail
                      ? range[1]
                        ? detail.Hex.slice(
                            range[0] * 2,
                            (range[0] + range[1]) * 2,
                          )
                        : detail.Hex
                      : "",
                  )
                  .catch(onError)
              }
            >
              <Copy size={13} />
            </button>
          </div>
          {detail ? (
            <Hex hex={detail.Hex} range={range} onRange={setRange} />
          ) : (
            <Empty
              title="Byte inspector"
              text="Field selection highlights its bytes here."
            />
          )}
        </div>
      </div>
      {extended !== null && (
        <Modal
          title="Optional TShark protocol dissection"
          onClose={() => setExtended(null)}
        >
          <Notice>
            Dissection of the selected archived frame. Encrypted data requires
            compatible user-supplied secrets; no automatic TLS decryption is
            claimed.
          </Notice>
          <pre className="json-view">{JSON.stringify(extended, null, 2)}</pre>
        </Modal>
      )}
    </section>
  );
}
function Tree({
  field: f,
  onSelect,
  depth,
}: {
  field: Field;
  onSelect: (n: number[]) => void;
  depth: number;
}) {
  if (f.Children?.length)
    return (
      <details open={depth < 1}>
        <summary onClick={() => onSelect([f.Offset, f.Length])}>
          {f.Name} <span>{f.Value}</span>
        </summary>
        <div className="tree-indent">
          {f.Children.map((v, i) => (
            <Tree key={i} field={v} onSelect={onSelect} depth={depth + 1} />
          ))}
        </div>
      </details>
    );
  return (
    <button
      className="tree-leaf"
      onClick={() => onSelect([f.Offset, f.Length])}
    >
      <span>{f.Name}:</span> {f.Value}
    </button>
  );
}
function Hex({
  hex,
  range,
  onRange,
}: {
  hex: string;
  range: number[];
  onRange: (v: number[]) => void;
}) {
  const arr = hex.match(/.{2}/g) || [];
  return (
    <div className="hex-content">
      {Array.from({ length: Math.ceil(arr.length / 16) }, (_, line) => {
        const start = line * 16,
          chunk = arr.slice(start, start + 16);
        return (
          <div className="hex-row" key={line}>
            <span className="hex-offset">
              {start.toString(16).padStart(4, "0")}
            </span>
            <span className="hex-bytes">
              {chunk.map((b, i) => (
                <button
                  key={i}
                  className={
                    start + i >= range[0] && start + i < range[0] + range[1]
                      ? "highlight"
                      : ""
                  }
                  onClick={() => onRange([start + i, 1])}
                >
                  {b}
                </button>
              ))}
            </span>
            <span className="hex-ascii">
              {chunk.map((b, i) => {
                const x = parseInt(b, 16);
                return (
                  <span
                    key={i}
                    className={
                      start + i >= range[0] && start + i < range[0] + range[1]
                        ? "highlight"
                        : ""
                    }
                  >
                    {x >= 32 && x < 127 ? String.fromCharCode(x) : "."}
                  </span>
                );
              })}
            </span>
          </div>
        );
      })}
    </div>
  );
}
