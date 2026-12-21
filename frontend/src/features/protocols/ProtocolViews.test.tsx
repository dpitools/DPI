import { afterEach, describe, expect, it, vi } from "vitest";
import { loadDNSPackets } from "./ProtocolViews";
import { setChannel } from "../../services/api";

function packet(Number: number, Protocol = "DNS") {
  return {
    Number, Protocol, Timestamp: "2026-12-14T00:00:00Z",
    Source: "192.0.2.10", Destination: "192.0.2.53",
    SrcPort: 42000, DstPort: 53, Info: "Standard query", FlowID: "dns",
    Length: 80, DNSQuestions: Protocol === "DNS" ? [`packet-${Number}.test`] : [],
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
  setChannel("primary");
});

describe("retained DNS observation selection", () => {
  it("finds DNS beyond the first 2,000 unrelated packets and loads every matching page in the original channel", async () => {
    const retained = [
      ...Array.from({ length: 2400 }, (_, index) => packet(index + 1, "TCP")),
      ...Array.from({ length: 2101 }, (_, index) => packet(index + 2401)),
    ];
    const fetcher = vi.fn(async (target: string) => {
      const request = new URL(target, "http://localhost");
      expect(request.pathname).toBe("/api/v1/packets");
      expect(request.searchParams.get("channel")).toBe("inner");
      expect(request.searchParams.get("filter")).toBe("dns");
      expect(request.searchParams.get("backend")).toBe("native");
      expect(request.searchParams.get("order")).toBe("asc");
      const after = Number(request.searchParams.get("after"));
      const matching = retained.filter(row => row.Protocol === "DNS" && row.Number > after);
      // The global channel can change while the next page is being prepared.
      setChannel("outer");
      return new Response(JSON.stringify({
        Packets: matching.slice(0, Number(request.searchParams.get("limit"))),
        Matching: matching.length, Retained: retained.length,
        Coverage: "retained window; complete capture is archived on disk",
      }));
    });
    vi.stubGlobal("fetch", fetcher);

    const result = await loadDNSPackets("inner", new AbortController().signal);

    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(fetcher.mock.calls.map(([target]) => target)).toEqual([
      "/api/v1/packets?filter=dns&limit=2000&after=0&order=asc&backend=native&channel=inner",
      "/api/v1/packets?filter=dns&limit=2000&after=4400&order=asc&backend=native&channel=inner",
    ]);
    expect(result.Packets.map(row => row.Number)).toEqual(
      retained.filter(row => row.Protocol === "DNS").map(row => row.Number),
    );
    expect(result).toMatchObject({ Matching: 2101, Retained: 4501, Coverage: "retained window; complete capture is archived on disk" });
  });

  it("bounds a growing live capture to the initial matching count", async () => {
    const fetcher = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({
        Packets: Array.from({ length: 2000 }, (_, index) => packet(index + 1)),
        Matching: 2001, Retained: 5000, Coverage: "retained window",
      })))
      .mockResolvedValueOnce(new Response(JSON.stringify({
        Packets: Array.from({ length: 2000 }, (_, index) => packet(index + 2001)),
        Matching: 4000, Retained: 9000, Coverage: "retained window",
      })));
    vi.stubGlobal("fetch", fetcher);

    const result = await loadDNSPackets("primary", new AbortController().signal);

    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(result.Packets).toHaveLength(2001);
    expect(result.Packets.at(-1)?.Number).toBe(2001);
    expect(result.Matching).toBe(2001);
    expect(result.Retained).toBe(5000);
  });

  it("preserves a retention shortfall instead of inventing missing DNS rows", async () => {
    vi.stubGlobal("fetch", vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({
        Packets: [packet(3001)], Matching: 3, Retained: 12000, Coverage: "retained window",
      })))
      .mockResolvedValueOnce(new Response(JSON.stringify({
        Packets: [], Matching: 0, Retained: 12000, Coverage: "retained window",
      }))));

    const result = await loadDNSPackets("outer", new AbortController().signal);

    expect(result.Packets).toHaveLength(1);
    expect(result.Matching).toBe(3);
  });

  it("returns a measured empty retained window", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify({
      Packets: [], Matching: 0, Retained: 8000, Coverage: "retained window",
    })));
    vi.stubGlobal("fetch", fetcher);

    expect(await loadDNSPackets("primary", new AbortController().signal)).toEqual({
      Packets: [], Matching: 0, Retained: 8000, Coverage: "retained window",
    });
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("discards a cancelled load before requesting another page", async () => {
    const controller = new AbortController();
    const fetcher = vi.fn(async () => {
      controller.abort();
      return new Response(JSON.stringify({ Packets: [packet(1)], Matching: 2, Retained: 2 }));
    });
    vi.stubGlobal("fetch", fetcher);

    await expect(loadDNSPackets("inner", controller.signal)).rejects.toBe(controller.signal.reason);
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("reports a failed later page instead of presenting partial results as complete", async () => {
    vi.stubGlobal("fetch", vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ Packets: [packet(1)], Matching: 2, Retained: 2 })))
      .mockResolvedValueOnce(new Response(JSON.stringify({ error: { message: "capture changed" } }), { status: 409 })));

    await expect(loadDNSPackets("primary", new AbortController().signal)).rejects.toThrow("capture changed");
  });
});
