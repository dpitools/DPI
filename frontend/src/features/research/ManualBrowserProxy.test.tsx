import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { ManualBrowserProxy } from "./ManualBrowserProxy";

describe("manual browser IPv4 policy", () => {
  it("explains that live proxy connections never attempt IPv6", () => {
    const markup = renderToStaticMarkup(<ManualBrowserProxy capabilities={{ value: { Methods: [], Browsers: [] }, busy: false, error: "" }} methods={{ value: [], busy: false, error: "" }} onBusyChange={() => {}} onError={() => {}} onAnalyze={() => {}} />);
    expect(markup).toContain("Live browser connections are IPv4-only.");
    expect(markup).toContain("IPv6 packet analysis remains available for offline captures.");
  });
});
