import type { Stats } from "../types";

let token = "";
let channel = "primary";
export class BackendUnavailableError extends Error {}
export const backendUnavailableMessage =
  "Cannot reach the MedoDPI backend. Keep the MedoDPI terminal open and check that it is listening on this address. Reconnecting automatically.";
export function isConnectionError(error: unknown) {
  return error instanceof BackendUnavailableError;
}

async function localFetch<T>(target: string, options: RequestInit, read: (response: Response) => Promise<T>): Promise<T> {
  const controller = new AbortController();
  const cancel = () => controller.abort(options.signal?.reason);
  if (options.signal?.aborted) cancel();
  else options.signal?.addEventListener("abort", cancel, { once: true });
  const timeout = options.method && options.method !== "GET"
    ? /\/(cancel|stop)(?:\?|$)/.test(target) ? 20000 : 330000
    : 8000;
  const timer = setTimeout(() => controller.abort(), timeout);
  try {
    return await read(await fetch(target, { ...options, signal: controller.signal }));
  } catch (error) {
    if (options.signal?.aborted) throw error;
    if (!controller.signal.aborted && !(error instanceof TypeError)) throw error;
    throw new BackendUnavailableError(controller.signal.aborted
      ? "The MedoDPI backend did not respond in time. Check its terminal and try again."
      : backendUnavailableMessage);
  } finally {
    clearTimeout(timer);
    options.signal?.removeEventListener("abort", cancel);
  }
}
export const setChannel = (v: string) => {
  channel = v;
};
export function url(path: string) {
  return (
    "/api/v1" +
    path +
    (path.includes("?") ? "&" : "?") +
    "channel=" +
    encodeURIComponent(channel)
  );
}
let booting: Promise<void> | null = null;
export function bootstrap(): Promise<void> {
  if (booting) return booting;
  booting = startSession().finally(() => {
    booting = null;
  });
  return booting;
}
async function startSession() {
  token = await localFetch("/api/v1/session", { credentials: "same-origin" }, async r => {
    if (!r.ok) throw Error("Local session could not start");
    return (await r.json()).Token;
  });
}
export async function api<T = any>(
  path: string,
  method = "GET",
  data?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const target = path.startsWith("/api/v1/") ? path : url(path);
  const request = (recover: boolean): Promise<T> =>
    localFetch(target, {
      signal,
      method,
      credentials: "same-origin",
      headers: {
        "X-Medo-Token": token,
        ...(data !== undefined ? { "Content-Type": "application/json" } : {}),
      },
      body: data === undefined ? undefined : JSON.stringify(data),
    }, async r => {
      if (r.status === 401 && recover && method === "GET") {
        await bootstrap();
        return request(false);
      }
      if (!r.ok) {
        let message = r.statusText;
        try {
          message = (await r.json()).error.message;
        } catch {}
        throw Error(message);
      }
      return r.json();
    });
  return request(true);
}
export async function upload(file: File): Promise<Stats> {
  return localFetch(
    url("/files/open?name=" + encodeURIComponent(file.name)),
    {
      method: "POST",
      headers: { "X-Medo-Token": token },
      body: file,
      credentials: "same-origin",
    }, async r => {
      if (!r.ok) {
        const v = await r.json();
        throw Error(v.error?.message || "Upload failed");
      }
      return r.json();
    },
  );
}
export function saveJSON(name: string, v: unknown) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([JSON.stringify(v, null, 2)], { type: "application/json" }),
  );
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

export async function uploadKeyLog(file: File) {
  return localFetch(url("/tls/keylog"), {
    method: "POST",
    credentials: "same-origin",
    headers: { "X-Medo-Token": token, "X-Medo-Confirm": "true" },
    body: file,
  }, async r => {
    if (!r.ok) {
      const e = await r.json();
      throw Error(e.error?.message || "Key-log import failed");
    }
    return r.json();
  });
}
