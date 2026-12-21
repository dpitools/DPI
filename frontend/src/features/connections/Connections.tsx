import { useState } from "react";
import { api, saveJSON } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Badge, Empty, Notice, bytes, date } from "../../components/UI";
import type { Flow, Stream } from "../../types";
export function Connections({
  revision,
  channel,
  onSelect,
}: {
  revision: number;
  channel: string;
  onSelect: (id: string) => void;
}) {
  const r = useResource<Flow[]>("/flows", [revision, channel], []);
  return (
    <div className="card">
      <div className="section-heading">
        <h3>Observed conversations</h3>
        <Badge>{r.value.length} retained flows</Badge>
      </div>
      {r.error && <Notice error>{r.error}</Notice>}
      {!r.value.length ? (
        <Empty />
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>CLIENT / SOURCE</th>
                <th>SERVER / DESTINATION</th>
                <th>TRANSPORT</th>
                <th>INFERRED STATE</th>
                <th>PACKETS</th>
                <th>BYTES</th>
                <th>RETRANSMISSIONS</th>
              </tr>
            </thead>
            <tbody>
              {r.value.map((f) => (
                <tr
                  key={f.ID}
                  onClick={() => onSelect(f.ID)}
                  tabIndex={0}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") onSelect(f.ID);
                  }}
                >
                  <td className="mono">{f.Client}</td>
                  <td className="mono">{f.Server}</td>
                  <td>{f.Transport}</td>
                  <td>
                    <Badge tone={f.Handshake ? "green" : "muted"}>
                      {f.State}
                    </Badge>
                  </td>
                  <td>{f.Packets}</td>
                  <td>{bytes(f.Bytes)}</td>
                  <td>
                    {f.Directions.reduce((a, d) => a + d.Retransmissions, 0)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
export function ConnectionInspector({
  id,
  channel,
  revision,
}: {
  id: string;
  channel: string;
  revision: number;
}) {
  const r = useResource<Flow | null>("/flows/" + id, [id, channel, revision], null),
    [policy, setPolicy] = useState("first"),
    [hex, setHex] = useState(false),
    [search, setSearch] = useState("");
  const streams = useResource<Stream[]>(
    "/flows/" + id + "/stream?policy=" + policy,
    [id, policy, channel, revision],
    [],
  );
  if (!r.value)
    return r.error ? (
      <Notice error>{r.error}</Notice>
    ) : (
      <Empty title="Choose a connection" />
    );
  const f = r.value;
  return (
    <div className="stack">
      <Notice>
        {f.StateEvidence}. A packet trace cannot reveal the complete internal
        endpoint TCP state.
      </Notice>
      <div className="card flow-header">
        <div>
          <Badge tone="teal">{f.Transport}</Badge>
          <h2>
            {f.Client} <span className="subtle">?</span> {f.Server}
          </h2>
          <p>
            {date(f.Start)} ? {date(f.End)}
          </p>
        </div>
        <Badge>
          {f.Handshake
            ? "Handshake observed"
            : "Handshake incomplete / missing"}
        </Badge>
      </div>
      <div className="two-col">
        {f.Directions.map((d, i) => (
          <div className="card direction" key={i}>
            <h3>{i === 0 ? "Client -> server" : "Server -> client"}</h3>
            <dl>
              {Object.entries({
                Endpoint: d.Endpoint,
                "Initial sequence": d.Initial ?? "not observed",
                "Highest observed sequence end (inferred)": d.Next ?? "unknown",
                "Latest ACK": d.Ack,
                "Advertised window": d.Window,
                "Window Scale offered": d.Scale ?? "not captured",
                "Effective window":
                  d.EffectiveWindow ?? "unknown ? handshake unavailable",
                Timestamp: d.TSRecent ?? "not observed",
                "Retransmissions (inferred)": d.Retransmissions,
                "Duplicate ACKs (inferred)": d.DuplicateACKs,
                Overlaps: d.Overlaps,
              }).map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd>{v}</dd>
                </div>
              ))}
            </dl>
          </div>
        ))}
      </div>
      <TLSMetadata id={id} channel={channel} revision={revision} />
      <div className="card">
        <div className="section-heading">
          <h3>Follow TCP stream</h3>
          <div className="controls">
            <select value={policy} onChange={(e) => setPolicy(e.target.value)}>
              <option value="first">First arrival wins</option>
              <option value="last">Last arrival wins</option>
            </select>
            <button onClick={() => setHex((x) => !x)}>
              {hex ? "ASCII" : "HEX"}
            </button>
            <button
              onClick={() => saveJSON("stream-" + id + ".json", streams.value)}
            >
              Export stream
            </button>
          </div>
        </div>
        <Notice>
          Policy-dependent reconstruction. Capture gaps are marked. TLS and VPN
          payloads remain encrypted unless separately decrypted.
        </Notice>
        <input
          className="stream-search"
          aria-label="Search stream"
          placeholder="Find text in reconstructed stream"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        {streams.error && <Notice error>{streams.error}</Notice>}
        {streams.value.map((s) => (
          <div className={"stream direction-" + s.Direction} key={s.Direction}>
            <div>
              <b>{s.Direction === 0 ? "CLIENT -> SERVER" : "SERVER -> CLIENT"}</b>
              <span>
                {bytes(s.Bytes)} ? {s.Gaps} gaps ? {s.Overlaps} overlapping
                bytes{s.Truncated ? " ? retention limit reached" : ""}
              </span>
            </div>
            <pre>
              {search && !s.Text.toLowerCase().includes(search.toLowerCase())
                ? "No text match in this direction"
                : hex
                  ? s.Hex
                  : s.Text || "[No payload observed]"}
            </pre>
          </div>
        ))}
      </div>
    </div>
  );
}

/** A focused TCP stream workspace, separate from the endpoint-state inspector. */
export function TCPStreamExplorer({
  id,
  channel,
  revision,
  onSelectStream,
  onSelectConnection,
}: {
  id?: string;
  channel: string;
  revision: number;
  onSelectStream: (id: string) => void;
  onSelectConnection: (id: string) => void;
}) {
  const flows = useResource<Flow[]>("/flows", [revision, channel], []);
  const tcpFlows = flows.value.filter((flow) => flow.Transport === "TCP");
  // The URL is authoritative: a deep link selects exactly its requested flow,
  // and an absent/expired ID must not silently fall back to another flow.
  const selected = tcpFlows.find((flow) => flow.ID === id);
  return (
    <div className="stack">
      <div className="card padded">
        <div className="section-heading">
          <div>
            <h2>Reassembled TCP payload</h2>
            <p>Inspect observed bytes in each direction, with gaps and overlap policy made explicit.</p>
          </div>
          <Badge>{tcpFlows.length} retained TCP streams</Badge>
        </div>
        {flows.error && <Notice error>{flows.error}</Notice>}
        <label>
          TCP conversation
          <select
            aria-label="TCP conversation"
            value={selected?.ID || ""}
            onChange={(event) => {
              if (event.currentTarget.value) {
                onSelectStream(event.currentTarget.value);
              }
            }}
          >
            <option value="" disabled>
              Choose a conversation
            </option>
            {tcpFlows.map((flow) => (
              <option key={flow.ID} value={flow.ID}>
                {flow.Client} ↔ {flow.Server} ({flow.Protocols.join(", ") || "TCP"})
              </option>
            ))}
          </select>
        </label>
      </div>
      {selected ? (
        <TCPStreamContents
          key={selected.ID}
          id={selected.ID}
          channel={channel}
          revision={revision}
          onSelectConnection={onSelectConnection}
        />
      ) : flows.busy ? (
        <Empty
          title="Loading TCP conversations"
          text="Waiting for the retained flow list before resolving the requested conversation."
        />
      ) : id ? (
        <Empty
          title="TCP conversation unavailable"
          text={
            flows.error
              ? `The requested conversation could not be checked: ${flows.error}`
              : "The requested conversation is not a retained TCP flow. Choose a listed conversation instead."
          }
        />
      ) : flows.error ? (
        <Empty
          title="TCP conversations unavailable"
          text="The retained flow list could not be loaded. Try opening this workspace again when the backend is available."
        />
      ) : tcpFlows.length ? (
        <Empty
          title="Choose a TCP conversation"
          text="Select a retained conversation above to follow its reconstructed payload."
        />
      ) : (
        <Empty
          title="No retained TCP streams"
          text="Open a capture with TCP traffic or start a passive capture to reconstruct observed conversation payloads."
        />
      )}
    </div>
  );
}

function TCPStreamContents({
  id,
  channel,
  revision,
  onSelectConnection,
}: {
  id: string;
  channel: string;
  revision: number;
  onSelectConnection: (id: string) => void;
}) {
  const [policy, setPolicy] = useState("first");
  const [hex, setHex] = useState(false);
  const [search, setSearch] = useState("");
  const streams = useResource<Stream[]>(
    "/flows/" + encodeURIComponent(id) + "/stream?policy=" + policy,
    [id, policy, channel, revision],
    [],
  );

  return (
    <div className="card">
      <div className="section-heading">
        <h2>Follow TCP stream</h2>
        <div className="controls">
          <label>
            Overlap policy
            <select aria-label="TCP overlap policy" value={policy} onChange={(event) => setPolicy(event.target.value)}>
              <option value="first">First arrival wins</option>
              <option value="last">Last arrival wins</option>
            </select>
          </label>
          <button onClick={() => setHex((current) => !current)}>{hex ? "ASCII" : "HEX"}</button>
          <button onClick={() => saveJSON("stream-" + id + ".json", streams.value)}>Export stream</button>
          <button onClick={() => onSelectConnection(id)}>Connection details</button>
        </div>
      </div>
      <Notice>
        Reconstructed from retained TCP packets. Missing capture bytes remain gaps; TLS/VPN payloads remain encrypted unless separately decrypted.
      </Notice>
      <label>
        Find in reconstructed payload
        <input
          className="stream-search"
          aria-label="Search stream"
          placeholder="Find text in reconstructed stream"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
      </label>
      {streams.error && <Notice error>{streams.error}</Notice>}
      {streams.value.map((stream) => {
        const hasMatch = !search || stream.Text.toLowerCase().includes(search.toLowerCase());
        return (
          <div className={"stream direction-" + stream.Direction} key={stream.Direction}>
            <div>
              <b>{stream.Direction === 0 ? "CLIENT → SERVER" : "SERVER → CLIENT"}</b>
              <span>
                {stream.Endpoint} · {bytes(stream.Bytes)} · {stream.Gaps} gaps · {stream.Overlaps} overlapping bytes
                {stream.Truncated ? " · retention limit reached" : ""}
              </span>
            </div>
            <pre>{!hasMatch ? "No text match in this direction" : hex ? stream.Hex : stream.Text || "[No payload observed]"}</pre>
          </div>
        );
      })}
      {!streams.error && streams.value.length === 0 && <Empty title="No stream payload observed" text="This TCP conversation has no retained reconstructable payload bytes." />}
    </div>
  );
}

function TLSMetadata({ id, channel, revision }: { id: string; channel: string; revision: number }) {
  const r = useResource<any[]>("/flows/" + id + "/tls", [id, channel, revision], []);
  return (
    <div className="card padded">
      <details>
        <summary>
          Plaintext TLS handshake metadata from the reconstructed stream
        </summary>
        <Notice>
          This parser joins observed handshake bytes across TLS records. Fields
          here are logical stream fields; packet byte offsets are unavailable.
          Encrypted payload remains encrypted.
        </Notice>
        {r.error && <Notice error>{r.error}</Notice>}
        {r.value.map((v: any) => (
          <section key={v.Direction}>
            <h3 style={{ marginTop: 18 }}>
              {v.Direction === 0 ? "Client" : "Server"} direction
            </h3>
            <dl>
              {v.Fields.map((f: any, i: number) => (
                <div key={i}>
                  <dt>{f.Name}</dt>
                  <dd>{f.Value}</dd>
                </div>
              ))}
            </dl>
            {v.Warnings.map((w: string, i: number) => (
              <p className="micro" key={i}>
                {w}
              </p>
            ))}
          </section>
        ))}
      </details>
    </div>
  );
}
