import { expect, test } from "@playwright/test";

const flows = [
  {
    ID: "tcp-stream-fixture",
    Client: "10.20.0.4:51000",
    Server: "10.20.0.8:8080",
    Transport: "TCP",
    State: "ESTABLISHED (inferred)",
    StateEvidence: "Fixture capture only",
    Start: "2026-12-14T10:00:00Z",
    End: "2026-12-14T10:00:01Z",
    Directions: [],
    Packets: 3,
    Bytes: 189,
    Resets: 0,
    Handshake: true,
    HandshakeMissing: false,
    WindowNegotiated: true,
    Protocols: ["TCP", "HTTP"],
  },
  {
    ID: "tls-flow-fixture",
    Client: "10.20.0.5:51001",
    Server: "203.0.113.8:443",
    Transport: "TCP",
    State: "ESTABLISHED (inferred)",
    StateEvidence: "Fixture capture only",
    Start: "2026-12-14T10:01:00Z",
    End: "2026-12-14T10:01:01Z",
    Directions: [],
    Packets: 8,
    Bytes: 1800,
    Resets: 0,
    Handshake: true,
    HandshakeMissing: false,
    WindowNegotiated: true,
    Protocols: ["TCP", "TLS"],
  },
  {
    ID: "quic-flow-fixture",
    Client: "10.20.0.6:51002",
    Server: "203.0.113.9:443",
    Transport: "UDP",
    State: "OBSERVED",
    StateEvidence: "Fixture capture only",
    Start: "2026-12-14T10:02:00Z",
    End: "2026-12-14T10:02:01Z",
    Directions: [],
    Packets: 2,
    Bytes: 320,
    Resets: 0,
    Handshake: false,
    HandshakeMissing: true,
    WindowNegotiated: false,
    Protocols: ["QUIC"],
  },
];

const dnsPacket = {
  Number: 17,
  Timestamp: "2026-12-14T10:03:00Z",
  Source: "10.20.0.7",
  Destination: "10.20.0.1",
  SrcPort: 53000,
  DstPort: 53,
  Protocol: "DNS",
  Info: "NOERROR · answer 93.184.216.34",
  FlowID: "dns-flow-fixture",
  Length: 91,
  DNSQuestions: ["lookup.medodpi.test"],
};

const tcpPacket = {
  Number: 18, Timestamp: flows[0].Start, Source: "10.20.0.4", Destination: "10.20.0.8",
  Protocol: "TCP", Info: "Fixture packet", FlowID: "tcp/fixture#1", Length: 64, Analysis: [], Warnings: [],
};

test.beforeEach(async ({ page }) => {
  let packetLink = false;
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const requestUrl = new URL(request.url());
    const path = requestUrl.pathname.replace("/api/v1", "");
    expect(request.method(), `Unexpected fixture API method for ${requestUrl.pathname}`).toBe("GET");
    let value: unknown;

    if (path === "/session") {
      value = { Token: "navigation-fixture" };
    } else if (path === "/capture/status") {
      value = {
        State: "idle", Error: "", FileID: "fixture", Interface: "", Packets: 16,
        Bytes: 2370, DecodeErrors: 0, DisplayEvicted: 0, PipelineDrops: 0,
        StorageFailures: 0, FlowEvictions: 0, BackendDrops: 0, Started: "",
        Protocols: { TCP: 11, TLS: 2, DNS: 1, QUIC: 2 }, Retained: 16, Paused: false,
      };
    } else if (path === "/system/interfaces" || path === "/research/catalogue") {
      value = [];
    } else if (path === "/experiments/status") {
      value = { Running: false };
    } else if (path === "/live/browser/proxy/status") {
      value = { State: "IDLE" };
    } else if (path === "/statistics/protocols") {
      value = { TCP: 11, TLS: 2, DNS: 1, QUIC: 2 };
    } else if (path === "/statistics/traffic") {
      value = [];
    } else if (path === "/packets" && requestUrl.searchParams.get("filter") === "dns") {
      expect(requestUrl.searchParams.get("limit")).toBe("2000");
      expect(requestUrl.searchParams.get("after")).toBe("0");
      expect(requestUrl.searchParams.get("order")).toBe("asc");
      expect(requestUrl.searchParams.get("backend")).toBe("native");
      expect(requestUrl.searchParams.get("channel")).toBe("primary");
      value = { Packets: [dnsPacket], Matching: 1, Retained: 16, Coverage: "Navigation fixture packet" };
    } else if (path === "/packets" && requestUrl.searchParams.get("filter") === "") {
      value = { Packets: [tcpPacket], Matching: 1, Retained: 16 };
    } else if (path === "/packets/18") {
      packetLink = true;
      value = { Packet: tcpPacket, Fields: [], Hex: "" };
    } else if (path === "/packets/17") {
      value = { Fields: [{ Name: "DNS", Value: "", Children: [
        { Name: "Transaction ID", Value: "0x0042" },
        { Name: "Question A", Value: "lookup.medodpi.test" },
        { Name: "Answer A", Value: "lookup.medodpi.test 93.184.216.34 TTL=60" },
      ] }] };
    } else if (path === "/flows") {
      value = packetLink ? [{ ...flows[0], ID: tcpPacket.FlowID }] : flows;
    } else if (path === "/flows/tcp-stream-fixture/stream" || path === "/flows/tcp%2Ffixture%231/stream") {
      value = [
        { Direction: 0, Endpoint: "10.20.0.4:51000", Text: "GET /stream-check HTTP/1.1\\r\\nHost: capture-only.test", Hex: "474554", Confidence: "Observed bytes", Bytes: 56, Gaps: 0, Overlaps: 0, Truncated: false, SequenceBase: 1 },
        { Direction: 1, Endpoint: "10.20.0.8:8080", Text: "HTTP/1.1 204 No Content", Hex: "48545450", Confidence: "Observed bytes", Bytes: 24, Gaps: 0, Overlaps: 0, Truncated: false, SequenceBase: 1 },
      ];
    } else if (path === "/flows/tls-flow-fixture/tls") {
      value = [
        { Direction: 0, Fields: [{ Name: "Visible SNI", Value: "secure.medodpi.test" }, { Name: "ALPN", Value: "h2" }, { Name: "Supported version", Value: "0x0304" }], Warnings: [], Evidence: "Logical reconstructed-stream fields" },
        { Direction: 1, Fields: [{ Name: "ServerHello legacy version", Value: "0x0303" }], Warnings: ["Fixture handshake only; application data remains encrypted"], Evidence: "Logical reconstructed-stream fields" },
      ];
    } else if (path === "/research/quic/connections") {
      value = {
        Connections: [{
          ID: "a1b2c3d4", CIDs: ["a1b2c3d4", "e5f60708"],
          LocalAddress: "10.20.0.6:51002", PeerAddress: "203.0.113.9:443",
          LastSeen: "2026-12-14T10:02:01Z", PathValidated: false,
          Events: [{ Kind: "CONNECTION_ID_OBSERVED", Validation: "UNKNOWN" }],
        }],
        Coverage: "Fixture long-header observations only; visible path changes are unvalidated.",
        Capability: { Status: "PASSIVE OBSERVATION", Reason: "No endpoint migration validation is claimed." },
      };
    } else {
      throw new Error(`Unexpected fixture API request: ${request.method()} ${requestUrl.pathname}${requestUrl.search}`);
    }

    await route.fulfill({ json: value });
  });
});

for (const workspace of ["analyzer", "capture"]) {
  test(`following a packet from ${workspace} opens the encoded stream route`, async ({ page }) => {
    await page.goto(`/${workspace}`);
    await page.locator(".packet-row").click();
    await page.getByTitle("Follow TCP stream", { exact: true }).click();
    await expect(page).toHaveURL("/streams/tcp%2Ffixture%231");
    await expect(page.getByLabel("TCP conversation")).toHaveValue(tcpPacket.FlowID);
    await expect(page.getByText("GET /stream-check", { exact: false })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Reassembled TCP payload" })).toBeVisible();
  });
}

test("workbench navigation opens distinct, evidence-based protocol and stream views", async ({ page }) => {
  const requests: string[] = [];
  page.on("request", (request) => requests.push(new URL(request.url()).pathname + new URL(request.url()).search));

  const workspaces = {
    dashboard: { title: "Overview", heading: "Traffic activity", level: 3 },
    streams: { title: "Follow TCP stream", heading: "Reassembled TCP payload", level: 2 },
    protocols: { title: "Protocol explorer", heading: "Observed protocol distribution", level: 2 },
    dns: { title: "DNS analysis", heading: "Captured DNS questions and responses", level: 2 },
    tls: { title: "TLS inspector", heading: "Reconstructed TLS handshake metadata", level: 2 },
    quic: { title: "QUIC analysis", heading: "Observed QUIC connection IDs and paths", level: 2 },
  };
  const expectWorkspace = async (path: keyof typeof workspaces, id?: string) => {
    const workspace = workspaces[path];
    await expect(page).toHaveURL((url) => url.pathname.replace(/\/$/, "") === `/${path}${id ? `/${id}` : ""}`);
    await expect(page.getByRole("heading", { name: workspace.title, exact: true, level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
    await expect(page.getByRole("heading", { name: workspace.heading, exact: true, level: workspace.level })).toBeVisible();
    for (const [otherPath, other] of Object.entries(workspaces)) {
      if (otherPath !== path) {
        await expect(page.getByRole("heading", { name: other.heading, exact: true, level: other.level })).toHaveCount(0);
      }
    }
    if (path !== "streams") await expect(page.getByLabel("TCP conversation", { exact: true })).toHaveCount(0);
    if (path !== "tls") await expect(page.getByLabel("TLS conversation", { exact: true })).toHaveCount(0);
  };

  await page.goto("/dashboard");
  await expectWorkspace("dashboard");
  await expect(page.getByText("Waiting for packet observations", { exact: true })).toBeVisible();
  await expect.poll(() => requests.some((request) => request.includes("/statistics/traffic"))).toBe(true);

  await page.getByRole("button", { name: "Follow TCP stream", exact: true }).click();
  await expectWorkspace("streams");
  const tcpConversation = page.getByLabel("TCP conversation", { exact: true });
  await expect(tcpConversation).toHaveValue("");
  await expect(tcpConversation.locator("option")).toHaveCount(3);
  await expect(page.getByText("Choose a TCP conversation", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Follow TCP stream", exact: true, level: 2 })).toHaveCount(0);
  expect(requests.some((request) => request.includes("/flows/tcp-stream-fixture/stream"))).toBe(false);
  await tcpConversation.selectOption("tcp-stream-fixture");
  await expectWorkspace("streams", "tcp-stream-fixture");
  await expect(page.getByRole("heading", { name: "Follow TCP stream", exact: true, level: 2 })).toBeVisible();
  await expect(page.getByText("GET /stream-check", { exact: false })).toBeVisible();
  await expect(page.getByText("HTTP/1.1 204 No Content", { exact: true })).toBeVisible();
  await expect(tcpConversation).toHaveValue("tcp-stream-fixture");
  await expect(tcpConversation.locator("option")).toHaveCount(3);
  expect(requests.some((request) => request.includes("/flows/tcp-stream-fixture/stream?policy=first"))).toBe(true);

  await page.getByRole("button", { name: "Protocol explorer", exact: true }).click();
  await expectWorkspace("protocols");
  await expect(page.getByText("11", { exact: true })).toBeVisible();
  await expect(page.getByText("TCP, HTTP", { exact: true })).toBeVisible();
  await expect(page.getByText("TCP, TLS", { exact: true })).toBeVisible();
  await expect(page.getByText("UDP", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "DNS analysis", exact: true }).click();
  await expectWorkspace("dns");
  await expect(page.getByText("lookup.medodpi.test", { exact: true })).toBeVisible();
  await expect(page.getByRole("columnheader")).toHaveText(["TIME", "SOURCE", "DESTINATION", "OBSERVED NAME", "PACKET DETAIL", "BYTES"]);
  await expect(page.getByText("NOERROR · answer 93.184.216.34", { exact: true })).toBeVisible();
  await expect(page.getByText("10.20.0.7:53000", { exact: true })).toBeVisible();
  await expect(page.getByText("10.20.0.1:53", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Inspect DNS packet 17", exact: true }).click();
  await expectWorkspace("dns");
  await expect(page.getByRole("heading", { name: "Decoded fields for DNS packet 17", exact: true, level: 3 })).toBeVisible();
  await expect(page.getByText("lookup.medodpi.test 93.184.216.34 TTL=60", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "TLS inspector", exact: true }).click();
  await expectWorkspace("tls");
  await expect(page.getByRole("heading", { name: "Decoded fields for DNS packet 17", exact: true, level: 3 })).toHaveCount(0);
  await expect(page.getByLabel("TLS conversation", { exact: true })).toHaveValue("tls-flow-fixture");
  await expect(page.getByText("secure.medodpi.test", { exact: true })).toBeVisible();
  await expect(page.getByText("0x0304", { exact: true })).toBeVisible();
  await expect(page.getByText("Fixture handshake only; application data remains encrypted", { exact: true })).toBeVisible();
  await expect(page.getByText("Only visible handshake metadata is shown. Encrypted TLS application data remains encrypted; no endpoint identity or successful decryption is inferred.", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "QUIC analysis", exact: true }).click();
  await expectWorkspace("quic");
  await expect(page.getByText("a1b2c3d4", { exact: true }).first()).toBeVisible();
  await expect(page.getByText(/e5f60708/)).toBeVisible();
  await expect(page.getByText("UNVALIDATED observation", { exact: true })).toBeVisible();
  await expect(page.getByText("203.0.113.9:443", { exact: true })).toBeVisible();

  expect(requests.some((request) => request.includes("/statistics/protocols"))).toBe(true);
  expect(requests).toContain("/api/v1/packets?filter=dns&limit=2000&after=0&order=asc&backend=native&channel=primary");
  expect(requests.some((request) => request.includes("/packets/17"))).toBe(true);
  expect(requests.some((request) => request.includes("/flows/tls-flow-fixture/tls"))).toBe(true);
  expect(requests.some((request) => request.includes("/research/quic/connections"))).toBe(true);
});
