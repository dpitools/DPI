import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.resetModules();
});
describe("local API session recovery and request isolation", () => {
  it("refreshes an expired session once and retries a safe read with its original channel URL", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(new Response("", { status: 401 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ Token: "fresh-token" }), { status: 200 }),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ Channel: "inner" }), { status: 200 }),
      );
    vi.stubGlobal("fetch", fetcher);
    const client = await import("./api");
    client.setChannel("inner");
    const result = await client.api("/packets");
    expect(result).toEqual({ Channel: "inner" });
    expect(fetcher).toHaveBeenCalledTimes(3);
    expect(fetcher.mock.calls[0][0]).toBe("/api/v1/packets?channel=inner");
    expect(fetcher.mock.calls[2][0]).toBe(fetcher.mock.calls[0][0]);
    expect(fetcher.mock.calls[2][1].headers["X-Medo-Token"]).toBe(
      "fresh-token",
    );
  });
  it("never repeats a mutation after authorization failure", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(
        new Response(
          JSON.stringify({ error: { message: "session required" } }),
          { status: 401 },
        ),
      );
    vi.stubGlobal("fetch", fetcher);
    const { api } = await import("./api");
    await expect(
      api("/capture/start", "POST", { Interface: "fake" }),
    ).rejects.toThrow("session required");
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
  it("bounds safe-read recovery to one attempt", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(new Response("", { status: 401 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ Token: "fresh" }), { status: 200 }),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ error: { message: "still unauthorized" } }),
          { status: 401 },
        ),
      );
    vi.stubGlobal("fetch", fetcher);
    const { api } = await import("./api");
    await expect(api("/flows")).rejects.toThrow("still unauthorized");
    expect(fetcher).toHaveBeenCalledTimes(3);
  });
  it("preserves the scoped URL and abort signal when the active channel changes", async () => {
    let resolve!: (response: Response) => void;
    const fetcher = vi.fn().mockImplementation(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    );
    vi.stubGlobal("fetch", fetcher);
    const client = await import("./api");
    client.setChannel("inner");
    const abort = new AbortController();
    const request = client.api("/packets/1", "GET", undefined, abort.signal);
    client.setChannel("outer");
    expect(fetcher.mock.calls[0][0]).toBe("/api/v1/packets/1?channel=inner");
    const signal = fetcher.mock.calls[0][1].signal as AbortSignal;
    expect(signal.aborted).toBe(false);
    abort.abort();
    expect(signal.aborted).toBe(true);
    resolve(new Response("{}", { status: 200 }));
    await request;
  });
  it("times out stalled reads even when a component supplies its own cancellation signal", async () => {
    vi.useFakeTimers();
    const fetcher = vi.fn((_target: string, options: RequestInit) =>
      new Promise<Response>((_resolve, reject) => {
        options.signal?.addEventListener("abort", () => reject(options.signal?.reason));
      }),
    );
    vi.stubGlobal("fetch", fetcher);
    const { api, BackendUnavailableError } = await import("./api");
    const caller = new AbortController();
    const outcome = api("/flows", "GET", undefined, caller.signal).catch(error => error);
    await vi.advanceTimersByTimeAsync(8000);
    expect(await outcome).toBeInstanceOf(BackendUnavailableError);
    expect((await outcome).message).toContain("did not respond in time");
    expect(caller.signal.aborted).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });
  it("preserves deliberate component cancellation without reporting a backend outage", async () => {
    const fetcher = vi.fn((_target: string, options: RequestInit) =>
      new Promise<Response>((_resolve, reject) => {
        options.signal?.addEventListener("abort", () => reject(options.signal?.reason));
      }),
    );
    vi.stubGlobal("fetch", fetcher);
    const { api, isConnectionError } = await import("./api");
    const caller = new AbortController();
    const outcome = api("/packets", "GET", undefined, caller.signal).catch(error => error);
    const reason = new Error("Component changed");
    caller.abort(reason);
    expect(await outcome).toBe(reason);
    expect(isConnectionError(await outcome)).toBe(false);
  });
  it("keeps the deadline active while reading the response body", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", vi.fn(async (_target: string, options: RequestInit) => ({
      ok: true,
      status: 200,
      json: () => new Promise((_resolve, reject) => {
        options.signal?.addEventListener("abort", () => reject(options.signal?.reason));
      }),
    })));
    const { api, BackendUnavailableError } = await import("./api");
    const outcome = api("/flows").catch(error => error);
    await vi.advanceTimersByTimeAsync(8000);
    expect(await outcome).toBeInstanceOf(BackendUnavailableError);
    expect(vi.getTimerCount()).toBe(0);
  });
});
