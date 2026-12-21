import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Badge, Empty, Notice, bytes } from "./UI";
describe("honest display states", () => {
  it("does not display unavailable counters as measured zero", () => {
    expect(bytes(Number.NaN)).toBe("?");
    expect(bytes(0)).toBe("0 B");
    expect(bytes(2048)).toBe("2.0 KiB");
  });
  it("renders an explicit empty state rather than fake traffic", () => {
    const html = renderToStaticMarkup(<Empty />);
    expect(html).toContain("No observations yet");
    expect(html).not.toContain("captured 1000");
  });
  it("renders status and evidence notices accessibly", () => {
    expect(
      renderToStaticMarkup(<Badge tone="amber">SIMULATED</Badge>),
    ).toContain("SIMULATED");
    expect(
      renderToStaticMarkup(<Notice error>Capture unavailable</Notice>),
    ).toContain("Capture unavailable");
  });
});
