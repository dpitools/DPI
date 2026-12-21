import { useEffect, useState } from "react";
import { api, isConnectionError, url } from "../services/api";
export function useResource<T>(path: string, deps: unknown[] = [], initial: T) {
  const identity = url(path);
  const [state, setState] = useState({
    identity,
    value: initial,
    error: "",
    busy: true,
  });
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let retry: ReturnType<typeof setTimeout> | undefined;
    setState((old) =>
      old.identity === identity
        ? { ...old, busy: true }
        : { identity, value: initial, error: "", busy: true },
    );
    api<T>(identity, "GET", undefined, controller.signal)
      .then((value) => {
        if (!controller.signal.aborted)
          setState({ identity, value, error: "", busy: false });
      })
      .catch((e) => {
        if (!controller.signal.aborted)
          setState((old) => ({
            identity,
            value: isConnectionError(e) && old.identity === identity ? old.value : initial,
            error: e instanceof Error ? e.message : String(e),
            busy: false,
          }));
        if (!controller.signal.aborted && isConnectionError(e))
          retry = setTimeout(() => setRevision(v => v + 1), 2000);
      });
    return () => { clearTimeout(retry); controller.abort(); };
  }, [identity, revision, ...deps]);
  const current =
    state.identity === identity
      ? state
      : { value: initial, error: "", busy: true };
  return {
    ...current,
    setValue: (value: T) => setState((old) => ({ ...old, identity, value })),
    refresh: () => setRevision((v) => v + 1),
  };
}
