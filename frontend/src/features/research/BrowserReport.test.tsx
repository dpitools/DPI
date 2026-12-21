import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { LiveReport } from "./LiveSession";
import type { Experiment } from "../../types";

function report(browser: string, outcome: string, loaded: boolean) {
  return renderToStaticMarkup(<LiveReport result={{
    Method: 39,
    Live: { Status: "COMPLETED", Browser: { Browser: browser }, Started: "2026-12-09T00:00:00Z", Ended: "2026-12-09T00:00:01Z", Outcome: {} },
    Assessment: { Outcome: outcome, Level: "CLIENT_CAPTURE_AND_BROWSER_TELEMETRY", ApplicationSucceeded: loaded, Detail: "Actual evidence" },
  } as Experiment} onAnalyze={() => {}} onError={() => {}} />);
}

describe("browser website evidence", () => {
  it("shows website results for TLS methods", () => {
    expect(report("chromium", "PAGE_LOADED_AFTER_METHOD; DPI_CAUSATION_UNVERIFIED", true)).toContain("Website result: loaded");
    expect(report("chromium", "PAGE_NOT_LOADED_AFTER_METHOD; FILTERING_CAUSE_UNCONFIRMED", false)).toContain("Website result: did not load");
  });
  it("never labels a manual browser or an unmeasured run as a failed website", () => {
    expect(report("manual", "MANUAL_BROWSER_RESULT_NOT_MEASURED", false)).toContain("Website result: check in your browser");
    expect(report("chromium", "", false)).toContain("Website result: not measured");
  });
});
