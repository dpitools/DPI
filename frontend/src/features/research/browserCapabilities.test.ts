import { describe, expect, it } from "vitest";
import { browserDecoySNIError, browserPathSupported, browserTargetError, suggestedDecoySNI, type BrowserCapability } from "./browserCapabilities";

describe("browser outbound path selection", () => {
  const tcp: BrowserCapability = {
    ID: 6, Name: "TCP overlap", BrowserVariants: [0], BrowserCompatible: true,
    BrowserPaths: ["DIRECT", "VPN_TUN"], Limitation: "Owned socket interception",
  };

  it("offers TCP packet operations through routed paths and blocks upstream proxy selection", () => {
    expect(browserPathSupported(tcp, "DIRECT")).toBe(true);
    expect(browserPathSupported(tcp, "VPN_TUN")).toBe(true);
    expect(browserPathSupported(tcp, "VPN_PROXY")).toBe(false);
  });

  it("requires explicit backend availability and path support", () => {
    expect(browserPathSupported(undefined, "DIRECT")).toBe(false);
    expect(browserPathSupported({ ...tcp, BrowserCompatible: false }, "DIRECT")).toBe(false);
    expect(browserPathSupported({ ...tcp, BrowserPaths: undefined }, "DIRECT")).toBe(false);
  });

  it("validates the selected adapter's URL scheme before starting", () => {
    const http = { ...tcp, ID: 24, BrowserScheme: "http" };
    expect(browserTargetError(http, "http://example.test/a?q=1")).toBe("");
    expect(browserTargetError(http, "https://example.test/")).toContain("HTTP URL");
    expect(browserTargetError(tcp, "https://example.test/")).toBe("");
    expect(browserTargetError(tcp, "http://example.test/")).toContain("HTTPS URL");
    expect(browserTargetError(tcp, "example.test")).toContain("absolute");
    expect(browserTargetError(tcp, "https://user:password@example.test/")).toContain("credentials");
    expect(browserTargetError(tcp, "https://example.test/#part")).toContain("fragment");
    expect(browserTargetError(tcp, "")).toBe("");
  });

  it("restricts live connections to IPv4 hostnames and generates a same-length SNI decoy", () => {
    expect(browserTargetError(tcp, "https://[2001:db8::1]/")).toContain("IPv4 only");
    expect(browserTargetError(tcp, "https://example.test:8443/")).toBe("");
    expect(suggestedDecoySNI("https://example.test/")).toBe("xxxxxxx.xxxx");
    expect(suggestedDecoySNI("https://[2001:db8::1]/")).toBe("");
    expect(suggestedDecoySNI("https://192.0.2.1/")).toBe("");
    expect(browserDecoySNIError("https://192.0.2.1/", "xxx.x.x.x")).toContain("not an IP address");
  });

  it("explains a missing, invalid, unequal-length, or unchanged decoy before start", () => {
    const target = "https://example.test/";
    expect(browserDecoySNIError("", "xxxxxxx.xxxx")).toContain("hostname first");
    expect(browserDecoySNIError(target, "bad..name....")).toContain("valid DNS hostname");
    expect(browserDecoySNIError(target, "short")).toContain("exactly 12 characters");
    expect(browserDecoySNIError(target, "example.test")).toContain("different");
    expect(browserDecoySNIError(target, "xxxxxxx.xxxx")).toBe("");
    expect(browserDecoySNIError("https://[2001:db8::1]/", "xxxxxxx.xxxx")).toContain("IPv4 destination");
  });
});
