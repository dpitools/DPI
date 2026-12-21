import { api, url } from "./api";

type Listener = { value: (value: any) => void; error?: (error: unknown) => void };
type Poll = { listeners: Set<Listener>; stop: () => void; latest?: unknown };
const polls = new Map<string, Poll>();

// Finite requests leave HTTP/1.1 connection slots available for STOP even when
// many application tabs are open. Components in one tab share each status poll.
export function subscribePolling<T>(
  path: string,
  onValue: (value: T) => void,
  onError?: (error: unknown) => void,
  intervalMS = 1000,
): () => void {
  const target = path.startsWith("/api/v1/") ? path : url(path);
  const listener: Listener = { value: onValue, error: onError };
  let poll = polls.get(target);
  if (!poll) {
    const listeners = new Set<Listener>();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let disposed = false;
    let controller: AbortController | undefined;
    poll = { listeners, stop: () => {
      disposed = true; clearTimeout(timer); controller?.abort();
    } };
    polls.set(target, poll);
    const current = poll;
    const refresh = async () => {
      controller = new AbortController();
      const deadline = setTimeout(() => controller?.abort(), 8000);
      try {
        const value = await api<T>(target, "GET", undefined, controller.signal);
        if (!disposed) {
          current.latest = value;
          for (const subscriber of listeners) subscriber.value(value);
        }
      } catch (error) {
        if (!disposed) for (const subscriber of listeners) subscriber.error?.(error);
      } finally {
        clearTimeout(deadline);
        if (!disposed) timer = setTimeout(refresh, intervalMS);
      }
    };
    timer = setTimeout(refresh, 0);
  }
  poll.listeners.add(listener);
  if (poll.latest !== undefined) onValue(poll.latest as T);
  const current = poll;
  return () => {
    current.listeners.delete(listener);
    if (!current.listeners.size) { current.stop(); polls.delete(target); }
  };
}
