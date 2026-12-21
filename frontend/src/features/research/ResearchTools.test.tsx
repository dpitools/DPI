import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  AdvancedExperimentResult,
  ComparisonView,
  EndpointView,
  supportsProtocol,
} from "./ResearchTools";
import type { Experiment, ParserProfile, ParserReport } from "../../types";
import { MethodRegistry } from "./Research";

const report: ParserReport = {
  ArtifactSHA256: "a".repeat(64),
  InputBytes: 40,
  Truncated: false,
  Evidence: "Named model comparison only",
  Results: [
    {
      Protocol: "HTTP",
      Profile: "strict",
      Implementation: "Reference",
      Version: "1",
      Complete: false,
      Boundaries: [{ Kind: "request", Start: 0, End: 40 }],
      Fields: { Host: "first.test" },
      Normalized: null,
      Unconsumed: 0,
      Errors: [{ Offset: 9, Message: "Conflicting Host" }],
      Warnings: [],
      Evidence: "No endpoint result",
    },
  ],
  Differences: [
    {
      LeftProfile: "strict",
      RightProfile: "alternate",
      Path: "$.Fields.Host",
      Left: "first.test",
      Right: "second.test",
    },
  ],
};
describe("protocol evidence presentation", () => {
  it("describes Methods 55 through 57 as active research entries", () => {
    const html = renderToStaticMarkup(<MethodRegistry onSelect={() => {}} />);
    expect(html).toContain("55–57");
    expect(html).not.toContain("reserved");
  });
  it("retains the exact disagreement, both interpretations and byte boundaries", () => {
    const html = renderToStaticMarkup(<ComparisonView report={report} />);
    expect(html).toContain("$.Fields.Host");
    expect(html).toContain("first.test");
    expect(html).toContain("second.test");
    expect(html).toContain("END (EXCLUSIVE)");
    expect(html).toContain("Incomplete / rejected");
    expect(html).toContain("Offset 9");
    expect(html).toContain(report.ArtifactSHA256);
    expect(html).not.toContain("bypass successful");
  });
  it("does not turn a missing endpoint measurement into application success", () => {
    const r = {
      Execution: "OFFLINE_ANALYSIS", Profile: "strict", Ended: "2026-12-04T00:00:01Z", Files: [], Inspector: null, EndpointModel: null, Baseline: null, SelectedStrategy: 0, PathContext: null,
      ID: "fixture",
      Method: 31,
      Name: "QUIC ACK research",
      Outcome: "INPUT_GENERATED",
      Evidence: "Offline analysis only",
      Started: "2026-12-04T00:00:00Z",
      Trials: [],
      Comparison: report,
    } as Experiment;
    const html = renderToStaticMarkup(
      <AdvancedExperimentResult
        result={r}
        onAnalyze={() => {}}
        onError={() => {}}
      />,
    );
    expect(html).toContain(
      "Endpoint acceptance and application success were not measured",
    );
    expect(html).not.toContain("Measured experimental endpoint");
    expect(renderToStaticMarkup(<EndpointView title="Endpoint" />)).toContain(
      "No endpoint measurement was collected",
    );
  });
  it("limits available parser selections to their declared protocol families", () => {
    const profile = { Protocols: ["HTTP/1.1", "h2c"] } as ParserProfile;
    expect(supportsProtocol(profile, "HTTP")).toBe(true);
    expect(supportsProtocol(profile, "DNS")).toBe(false);
    expect(supportsProtocol({ Protocols: ["HTTP-STREAM"] } as ParserProfile, "HTTP-STREAM")).toBe(true);
    expect(supportsProtocol({ Protocols: ["HTTP/1.1"] } as ParserProfile, "HTTP-STREAM")).toBe(false);
    expect(supportsProtocol({ Protocols: ["HTTP-STREAM"] } as ParserProfile, "HTTP")).toBe(false);
    expect(supportsProtocol({ Protocols: ["IPV6"] } as ParserProfile, "IP")).toBe(false);
    expect(supportsProtocol({ Protocols: ["TCP-URG"] } as ParserProfile, "TCP")).toBe(false);
    expect(supportsProtocol({ Protocols: ["TCP-URG"] } as ParserProfile, "TCP-URG")).toBe(true);
    expect(supportsProtocol({ Protocols: ["h2c"] } as ParserProfile, "HTTP")).toBe(true);
  });
});
