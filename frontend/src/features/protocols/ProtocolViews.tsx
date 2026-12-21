import { useEffect, useState } from "react";
import { Badge, Empty, Notice, bytes } from "../../components/UI";
import { useResource } from "../../hooks/useResource";
import { api } from "../../services/api";
import type { Field, Flow } from "../../types";

interface ObservedPacket {
  Number: number;
  Timestamp: string;
  Source: string;
  Destination: string;
  SrcPort: number;
  DstPort: number;
  Protocol: string;
  Info: string;
  FlowID: string;
  Length: number;
  DNSQuestions?: string[];
}

interface PacketResult {
  Packets: ObservedPacket[];
  Matching: number;
  Retained: number;
  Coverage?: string;
}

export async function loadDNSPackets(channel: string, signal: AbortSignal): Promise<PacketResult> {
  let after = 0;
  let result: PacketResult | undefined;
  do {
    signal.throwIfAborted();
    const page = await api<PacketResult>(
      `/api/v1/packets?filter=dns&limit=2000&after=${after}&order=asc&backend=native&channel=${encodeURIComponent(channel)}`,
      "GET", undefined, signal,
    );
    signal.throwIfAborted();
    result ??= { ...page, Packets: [] };
    const rows = page.Packets.slice(0, result.Matching - result.Packets.length);
    if (!rows.length) break;
    const next = rows[rows.length - 1].Number;
    if (next <= after) throw Error("DNS packet pagination did not advance; refresh the capture view.");
    result.Packets.push(...rows);
    after = next;
    // Matching counts only rows after this request's cursor. Bound the load to
    // the first response's count so a live capture cannot keep it running forever.
    if (page.Packets.length >= page.Matching) break;
  } while (result.Packets.length < result.Matching);
  return result;
}

interface TLSDirection {
  Direction: number;
  Fields: { Name: string; Value: string }[];
  Warnings: string[];
  Evidence?: string;
}

interface QUICObservation {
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
}

export function ProtocolExplorer({ revision, channel }: { revision: number; channel: string }) {
  const protocols = useResource<Record<string, number>>("/statistics/protocols", [revision, channel], {});
  const flows = useResource<Flow[]>("/flows", [revision, channel], []);
  const counts = Object.entries(protocols.value).sort((a, b) => b[1] - a[1]);

  return (
    <div className="stack">
      <section className="card padded">
        <div className="section-heading">
          <div>
            <h2>Observed protocol distribution</h2>
            <p>Decoder classifications from the selected capture channel.</p>
          </div>
          <Badge>{counts.reduce((sum, [, count]) => sum + count, 0).toLocaleString()} classified packets</Badge>
        </div>
        {protocols.error && <Notice error>{protocols.error}</Notice>}
        {counts.length ? (
          <div className="protocol-bars">
            {counts.map(([name, count], index) => (
              <div key={name}>
                <div><span><i style={{ background: ["#45d9ba", "#82a8ff", "#bb98f5", "#e9bc78", "#68c0dd", "#f58c9b"][index % 6] }} />{name}</span><b>{count.toLocaleString()}</b></div>
                <div className="bar-track"><div style={{ width: `${(count / Math.max(1, ...counts.map(([, value]) => value))) * 100}%` }} /></div>
              </div>
            ))}
          </div>
        ) : (
          <Empty title="No protocol observations" text="Open a capture or start passive capture to see packets classified by the decoder." />
        )}
      </section>
      <section className="card">
        <div className="section-heading">
          <div><h2>Conversations by observed protocol</h2><p>Protocol labels come from packets retained for each flow.</p></div>
          <Badge>{flows.value.length} retained flows</Badge>
        </div>
        {flows.error && <Notice error>{flows.error}</Notice>}
        {flows.value.length ? (
          <div className="table-wrap"><table>
            <thead><tr><th>CLIENT / SOURCE</th><th>SERVER / DESTINATION</th><th>TRANSPORT</th><th>OBSERVED PROTOCOLS</th><th>PACKETS</th><th>BYTES</th></tr></thead>
            <tbody>{flows.value.map((flow) => <tr key={flow.ID}>
              <td className="mono">{flow.Client}</td><td className="mono">{flow.Server}</td><td>{flow.Transport}</td>
              <td>{flow.Protocols.length ? flow.Protocols.join(", ") : "No application protocol classified"}</td><td>{flow.Packets.toLocaleString()}</td><td>{bytes(flow.Bytes)}</td>
            </tr>)}</tbody>
          </table></div>
        ) : <Empty title="No retained conversations" text="Flow summaries appear after packets are captured or a capture file is opened." />}
      </section>
    </div>
  );
}

export function DNSAnalysis({ revision, channel }: { revision: number; channel: string }) {
  const [result, setResult] = useState<{ channel: string; value: PacketResult | null; error: string; busy: boolean }>({ channel, value: null, error: "", busy: true });
  const protocolCounts = useResource<Record<string, number> | null>("/statistics/protocols", [revision, channel], null);
  const [selectedPacket, setSelectedPacket] = useState<number | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    setResult((previous) => ({ channel, value: previous.channel === channel ? previous.value : null, error: "", busy: true }));
    loadDNSPackets(channel, controller.signal).then((value) => {
      if (!controller.signal.aborted) setResult({ channel, value, error: "", busy: false });
    }).catch((error: unknown) => {
      if (!controller.signal.aborted) setResult({ channel, value: null, error: error instanceof Error ? error.message : String(error), busy: false });
    });
    return () => controller.abort();
  }, [revision, channel]);
  const value = result.channel === channel ? result.value : null;
  const packets = value?.Packets ?? [];
  const selected = packets.find((packet) => packet.Number === selectedPacket);
  useEffect(() => {
    if (selectedPacket !== null && value && !selected) setSelectedPacket(null);
  }, [selectedPacket, value, selected]);
  const questionCount = packets.reduce((sum, packet) => sum + (packet.DNSQuestions?.length || 0), 0);
  const dnsCount = protocolCounts.error || !protocolCounts.value ? null : protocolCounts.value.DNS ?? 0;

  return (
    <div className="stack">
      <div className="metrics">
        <div className="card metric"><div><span>DNS PACKETS</span></div><strong>{dnsCount === null ? "?" : dnsCount.toLocaleString()}</strong><small>DNS packets counted for this capture channel, including evicted rows</small></div>
        <div className="card metric"><div><span>QUESTIONS OBSERVED</span></div><strong>{value ? questionCount.toLocaleString() : "?"}</strong><small>Names decoded from loaded DNS packets</small></div>
        <div className="card metric"><div><span>RETAINED DNS ROWS</span></div><strong>{value ? packets.length.toLocaleString() : "?"}</strong><small>DNS rows loaded from the retained packet window</small></div>
      </div>
      <section className="card">
        <div className="section-heading"><div><h2>Captured DNS questions and responses</h2><p>Names and packet details decoded from the selected channel; no external lookups are performed.</p></div><Badge>{packets.length} displayed</Badge></div>
        {result.error && <Notice error>{result.error}</Notice>}
        {protocolCounts.error && <Notice error>DNS packet count unavailable: {protocolCounts.error}</Notice>}
        {result.busy && <p role="status">Loading retained DNS packets…</p>}
        {packets.length ? (
          <div className="table-wrap"><table>
            <thead><tr><th>TIME</th><th>SOURCE</th><th>DESTINATION</th><th>OBSERVED NAME</th><th>PACKET DETAIL</th><th>BYTES</th></tr></thead>
            <tbody>{packets.map((packet) => <tr key={packet.Number}>
              <td>{new Date(packet.Timestamp).toLocaleString()}</td><td className="mono">{packet.Source}:{packet.SrcPort}</td><td className="mono">{packet.Destination}:{packet.DstPort}</td>
              <td className="mono">{packet.DNSQuestions?.length ? packet.DNSQuestions.join(", ") : "No question name decoded"}</td><td>{packet.Info}</td><td>{bytes(packet.Length)} <button className="small" aria-label={`Inspect DNS packet ${packet.Number}`} onClick={() => setSelectedPacket(packet.Number)}>Inspect</button></td>
            </tr>)}</tbody>
          </table></div>
        ) : !result.busy && !result.error && <Empty title="No retained DNS packets" text="No DNS rows are available in this channel's retained packet window. Previously counted DNS packets may have been evicted; reopen the archived capture to inspect them." />}
        {selected && <DNSPacketDetails key={selected.Number} packet={selected.Number} channel={channel} revision={revision} />}
        {value && <p className="micro">{value.Matching.toLocaleString()} DNS packets matched among {value.Retained.toLocaleString()} retained packets when loading began. Live retention can change while pages load.</p>}
        {value?.Coverage && <p className="micro">Coverage: {value.Coverage}</p>}
      </section>
    </div>
  );
}

function DNSPacketDetails({ packet, channel, revision }: { packet: number; channel: string; revision: number }) {
  const details = useResource<{ Fields: Field[] } | null>("/packets/" + packet, [channel, revision], null);
  return (
    <section className="card padded">
      <h3>Decoded fields for DNS packet {packet}</h3>
      {details.error && <Notice error>{details.error}</Notice>}
      {details.value?.Fields.length ? <ObservedFields fields={details.value.Fields} /> : !details.error && <Empty title="No decoded DNS fields" text="The packet details endpoint returned no protocol fields for this observation." />}
    </section>
  );
}

function ObservedFields({ fields }: { fields: Field[] }) {
  return <dl>{fields.map((field, index) => <div key={`${field.Name}-${index}`}>
    <dt>{field.Name}</dt><dd>{field.Value || "—"}</dd>
    {field.Children?.length ? <ObservedFields fields={field.Children} /> : null}
  </div>)}</dl>;
}

export function TLSAnalysis({ revision, channel }: { revision: number; channel: string }) {
  const flows = useResource<Flow[]>("/flows", [revision, channel], []);
  const tlsFlows = flows.value.filter((flow) => flow.Protocols.includes("TLS"));
  const [selectedId, setSelectedId] = useState("");

  useEffect(() => {
    if (!tlsFlows.some((flow) => flow.ID === selectedId)) setSelectedId(tlsFlows[0]?.ID || "");
  }, [selectedId, flows.value]);

  const selected = tlsFlows.find((flow) => flow.ID === selectedId);
  return (
    <div className="stack">
      <section className="card padded">
        <div className="section-heading"><div><h2>Reconstructed TLS handshake metadata</h2><p>Inspect fields parsed from retained TCP stream bytes.</p></div><Badge>{tlsFlows.length} TLS-classified flows</Badge></div>
        {flows.error && <Notice error>{flows.error}</Notice>}
        {tlsFlows.length > 0 && <label>TLS conversation<select aria-label="TLS conversation" value={selected?.ID || ""} onChange={(event) => setSelectedId(event.target.value)}>
          {tlsFlows.map((flow) => <option key={flow.ID} value={flow.ID}>{flow.Client} ↔ {flow.Server} · {flow.ID}</option>)}
        </select></label>}
      </section>
      {selected ? <TLSFlowDetails key={selected.ID} id={selected.ID} channel={channel} revision={revision} /> : <Empty title="No TLS handshake observations" text="TLS metadata is shown only when a retained TCP flow contains bytes the TLS parser can reconstruct. Encrypted application data is not presented as plaintext." />}
    </div>
  );
}

function TLSFlowDetails({ id, channel, revision }: { id: string; channel: string; revision: number }) {
  const result = useResource<TLSDirection[]>("/flows/" + encodeURIComponent(id) + "/tls", [id, channel, revision], []);
  return (
    <section className="card">
      <div className="section-heading"><h2>Handshake fields</h2><Badge>{result.value.reduce((sum, direction) => sum + direction.Fields.length, 0)} parsed fields</Badge></div>
      {result.error && <Notice error>{result.error}</Notice>}
      {result.value.map((direction) => <div className="card padded" key={direction.Direction}>
        <h3>{direction.Direction === 0 ? "Client → server" : "Server → client"}</h3>
        {direction.Evidence && <p className="micro">{direction.Evidence}</p>}
        {direction.Fields.length ? <dl>{direction.Fields.map((field, index) => <div key={`${field.Name}-${index}`}><dt>{field.Name}</dt><dd>{field.Value}</dd></div>)}</dl> : <Empty title="No complete handshake fields" text="No fields were decoded in this direction; the handshake may be absent, encrypted, or incomplete." />}
        {direction.Warnings.map((warning, index) => <Notice key={index}>{warning}</Notice>)}
      </div>)}
      {!result.error && result.value.length === 0 && <Empty title="No reconstructed TLS records" text="The selected flow did not yield TLS handshake records in its retained stream." />}
      <Notice>Only visible handshake metadata is shown. Encrypted TLS application data remains encrypted; no endpoint identity or successful decryption is inferred.</Notice>
    </section>
  );
}

export function QUICAnalysis({ revision, channel }: { revision: number; channel: string }) {
  const result = useResource<QUICObservation>("/research/quic/connections", [revision, channel], { Connections: [], Coverage: "", Capability: { Status: "Unknown", Reason: "Capability was not reported." } });
  return (
    <div className="stack">
      <section className="card padded">
        <div className="section-heading"><div><h2>Observed QUIC connection IDs and paths</h2><p>Passive long-header observations from the selected capture channel.</p></div><Badge tone="amber">{result.value.Capability.Status}</Badge></div>
        {result.error && <Notice error>{result.error}</Notice>}
        {result.value.Coverage && <Notice>{result.value.Coverage}</Notice>}
        <p>{result.value.Capability.Reason}</p>
        {result.value.Connections.length ? (
          <div className="table-wrap"><table>
            <thead><tr><th>OBSERVED CONNECTION ID</th><th>CONNECTION IDS</th><th>LOCAL ADDRESS</th><th>PEER ADDRESS</th><th>PATH STATUS</th><th>EVENTS</th></tr></thead>
            <tbody>{result.value.Connections.map((connection) => <tr key={connection.ID}>
              <td className="mono">{connection.ID}</td><td className="mono">{connection.CIDs.join(", ") || "None observed"}</td><td className="mono">{connection.LocalAddress}</td><td className="mono">{connection.PeerAddress}</td>
              <td><Badge tone={connection.PathValidated ? "green" : "amber"}>{connection.PathValidated ? "Validated by adapter" : "UNVALIDATED observation"}</Badge></td><td>{connection.Events.length}</td>
            </tr>)}</tbody>
          </table></div>
        ) : <Empty title="No retained QUIC long-header observations" text="Open a capture with visible QUIC long headers or capture traffic on the selected channel. Short-header contents remain encrypted and are not decoded here." />}
      </section>
    </div>
  );
}
