import { useState } from "react";
import { api, saveJSON } from "../../services/api";
import { useResource } from "../../hooks/useResource";
import { Notice } from "../../components/UI";
import { StopLiveButton } from "./LiveSession";
import type { Method } from "../../types";

type Step = { Method: number; Variant: number };
type Check = {
  Status: string; ExecutionAvailable: boolean; ConnectionScope: string; Reasons: string[];
  Steps: { Index: number; Method: number; Variant: number; Name: string; Missing: string[] }[];
};
type ChainResult = {
  ID: string; Outcome: string; Evidence: string; Error: string;
  Assessment: { Outcome: string; ApplicationSucceeded: boolean };
  BaselineEndpoint?: { ApplicationSucceeded: boolean };
  Endpoint?: { HandshakeComplete: boolean; Error: string };
  Chain: {
    Client: string; Server: string;
    Steps: { Index: number; Method: number; Variant: number; Changed: boolean; InputSHA256: string; OutputSHA256: string; RecordLengths: number[] }[];
  };
};

export function MethodChain({ onError }: { onError: (e: unknown) => void }) {
  const methods = useResource<Method[]>("/methods", [], []);
  const [steps, setSteps] = useState<Step[]>([{ Method: 7, Variant: 4 }, { Method: 38, Variant: 1 }]);
  const [check, setCheck] = useState<Check | null>(null);
  const [result, setResult] = useState<ChainResult | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  function change(next: Step[]) { setSteps(next); setCheck(null); setResult(null); setConfirmed(false); }
  function move(index: number, delta: number) {
    const next = [...steps];
    [next[index], next[index + delta]] = [next[index + delta], next[index]];
    change(next);
  }
  async function preflight() {
    setBusy(true); setCheck(null); setResult(null);
    try { setCheck(await api<Check>("/experiments/chain/compatibility", "POST", { Steps: steps })); }
    catch (error) { onError(error); } finally { setBusy(false); }
  }
  async function run() {
    setBusy(true); setResult(null);
    try { setResult(await api<ChainResult>("/experiments/chain/run", "POST", { Steps: steps, Confirmed: confirmed })); }
    catch (error) { onError(error); } finally { setBusy(false); }
  }
  return <div className="card padded stack method-chain">
    <h3>Method chain — one TCP connection</h3>
    <p>Add ordered steps, including repeated methods. Every supported step processes the same candidate connection. Methods 7, 37 (variants 1–3), 38 (variants 0–2), and 39 can compose TLS record operations on the app-owned local endpoint.</p>
    <p className="micro">Fragmentation steps retain earlier record boundaries and may split records further. Later version steps update record headers. Repeating an already satisfied operation is reported as unchanged.</p>
    <fieldset disabled={busy} className="stack">
      {steps.map((step, index) => <div className="controls" key={index}>
        <label>Step {index + 1} method<select aria-label={`Chain step ${index + 1} method`} value={step.Method} onChange={e => change(steps.map((s, i) => i === index ? { Method: Number(e.target.value), Variant: 0 } : s))}>
          {methods.value.map(m => <option value={m.ID} key={m.ID}>{m.ID}. {m.Name}</option>)}
        </select></label>
        <label>Variant<select aria-label={`Chain step ${index + 1} variant`} value={step.Variant} onChange={e => change(steps.map((s, i) => i === index ? { ...s, Variant: Number(e.target.value) } : s))}>
          {methods.value.find(m => m.ID === step.Method)?.Variants?.map((v, i) => <option value={i} key={i}>{i}. {v}</option>)}
        </select></label>
        <button aria-label={`Move chain step ${index + 1} up`} disabled={index === 0} onClick={() => move(index, -1)}>Up</button>
        <button aria-label={`Move chain step ${index + 1} down`} disabled={index === steps.length - 1} onClick={() => move(index, 1)}>Down</button>
        <button aria-label={`Duplicate chain step ${index + 1}`} disabled={steps.length >= 16} onClick={() => change([...steps.slice(0, index + 1), { ...step }, ...steps.slice(index + 1)])}>Duplicate</button>
        <button aria-label={`Remove chain step ${index + 1}`} disabled={steps.length <= 2} onClick={() => change(steps.filter((_, i) => i !== index))}>Remove</button>
      </div>)}
      <button disabled={steps.length >= 16 || !methods.value.length} onClick={() => change([...steps, { Method: 7, Variant: 4 }])}>Add chain step</button>
      <button disabled={!methods.value.length} onClick={preflight}>Check chain compatibility</button>
    </fieldset>
    {methods.error && <Notice error>{methods.error}</Notice>}
    {check && <div className="stack" role="status">
      <b>Chain: {check.Status}</b><p>{check.ConnectionScope}</p>
      {check.Reasons.map((reason, i) => <Notice key={i} error>{reason}</Notice>)}
    </div>}
    <label><input type="checkbox" disabled={busy} checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />I authorize the disposable local TLS endpoint test.</label>
    <div className="controls">
      <button disabled={busy || !confirmed || !check?.ExecutionAvailable} onClick={run}>{busy ? "Working…" : "Run chain on one local TCP connection"}</button>
      {busy && <StopLiveButton onError={onError} />}
    </div>
    <p className="micro">This chain test uses loopback without a browser or VPN. It measures the TLS handshake and a known application response. A separate baseline connection provides a control. Unsupported chains send no traffic.</p>
    {result && <div className="stack" role="status">
      <h4>Chain result: {result.Assessment.Outcome}</h4>
      <p>Baseline application response: {result.BaselineEndpoint?.ApplicationSucceeded ? "received" : "not confirmed"}. Candidate TLS handshake: {result.Endpoint?.HandshakeComplete ? "completed" : "not completed"}. Candidate application response: {result.Assessment.ApplicationSucceeded ? "received" : "not confirmed"}.</p>
      {result.Chain.Client && <p>Candidate TCP connection: {result.Chain.Client} → {result.Chain.Server}</p>}
      {(result.Error || result.Endpoint?.Error) && <Notice error>{result.Error || result.Endpoint?.Error}</Notice>}
      <table><thead><tr><th>Step</th><th>Method / variant</th><th>Operation</th><th>Output records</th></tr></thead><tbody>{result.Chain.Steps.map(s => <tr key={s.Index}><td>{s.Index}</td><td>{s.Method} / {s.Variant}</td><td>{s.Changed ? "Changed record framing" : "Unchanged (already satisfied or control)"}</td><td>{s.RecordLengths.length}</td></tr>)}</tbody></table>
      <Notice>{result.Evidence}</Notice>
      <button onClick={() => saveJSON(`method-chain-${result.ID}.json`, result)}>Export chain report</button>
    </div>}
  </div>;
}
