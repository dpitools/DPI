export type BrowserCapability = {
  ID: number;
  Name: string;
  BrowserVariants: number[];
  BrowserCompatible: boolean;
  BrowserPaths?: string[];
  BrowserScheme?: string;
  BrowserTransport?: string;
  ManualCompatible?: boolean;
  ManualTargetRequired?: boolean;
  ObservationOnly?: boolean;
  DiagnosticVariants?: number[];
  Limitation: string;
};

export type OutboundInterfaceInfo = {
  Name: string;
  MTU: number;
  IPv4: string[];
};

export type BrowserCapabilities = {
  Methods: BrowserCapability[];
  Browsers: { ID: string; Name: string; Integration: string; Reason?: string }[];
  BrowserLaunchError?: string;
  ManualProxy?: boolean;
  IPVersion?: number;
  DOHPresets?: string[];
  OutboundInterfaces?: OutboundInterfaceInfo[];
};

export type BrowserStep = { Method: number; Variant: number };
export type BrowserSelection = BrowserStep & {
  Chain?: BrowserStep[] | null;
  Mode: string;
  Target?: string;
  Interface?: string;
  OutboundInterface?: string;
  DOH?: string;
  Baseline?: boolean;
  ObservationOnly?: boolean;
};

export function browserSelectionLabel(selection: BrowserSelection) {
  const step = (s: BrowserStep) => `Method ${s.Method} · variant ${s.Variant}`;
  const label = selection.Baseline ? "Baseline · unchanged traffic (37/2)"
    : selection.Chain?.length ? selection.Chain.map(step).join(" → ")
    : step(selection) + (selection.ObservationOnly ? " · observation only" : "");
  const path = selection.Mode === "VPN_PROXY" ? "Local VPN proxy"
    : selection.Mode === "VPN_TUN" ? "VPN tunnel" : "System route";
  return [label, path, selection.Mode === "VPN_TUN" && selection.Interface, selection.Mode === "DIRECT" && selection.OutboundInterface && `NIC ${selection.OutboundInterface}`, selection.DOH && `DoH ${selection.DOH}`, selection.Target].filter(Boolean).join(" · ");
}

export function browserMethodName(method: BrowserCapability | undefined, fallback: string) {
  if (!method?.ObservationOnly) return fallback;
  return (method.ID === 12 ? "Recent path comparison" : "TCP handshakes and resets") + " · observation only";
}

export function browserPathSupported(capability: BrowserCapability | undefined, mode: string) {
  return !!capability?.BrowserCompatible && (capability.BrowserPaths?.includes(mode) ?? false);
}

export function browserTargetError(capability: BrowserCapability | undefined, target: string) {
  if (!target) return "";
  const scheme = capability?.BrowserScheme || "https";
  try {
    const url = new URL(target);
    if (url.protocol !== `${scheme}:` || !url.hostname || url.username || url.password || url.hash) {
      return `Enter an absolute ${scheme.toUpperCase()} URL without credentials or a fragment.`;
    }
    if (url.hostname.startsWith("[") || url.hostname.includes(":")) {
      return "Live browser connections use IPv4 only. IPv6 packet analysis remains available for offline captures.";
    }
    return "";
  } catch { /* Explain an incomplete or invalid URL alongside the controls. */ }
  return `Enter an absolute ${scheme.toUpperCase()} URL without credentials or a fragment.`;
}

export function suggestedDecoySNI(target: string) {
  try {
    const hostname = new URL(target).hostname;
    if (!hostname || hostname.includes(":") || hostname.startsWith("[") || isIPAddress(hostname)) return "";
    const suggestion = hostname.replace(/[a-z0-9]/gi, "x");
    return isDNSHostname(suggestion) && suggestion.length === hostname.length && suggestion.toLowerCase() !== hostname.toLowerCase()
      ? suggestion
      : "";
  } catch {
    return "";
  }
}

export function browserDecoySNIError(target: string, decoy: string) {
  if (!target) return "Enter the exact authorized HTTPS hostname first.";
  let hostname: string;
  try {
    const url = new URL(target);
    if (url.protocol !== "https:" || !url.hostname || url.username || url.password || url.hash || url.hostname.startsWith("[") || url.hostname.includes(":")) {
      return "Use an authorized HTTPS DNS hostname with an IPv4 destination; IPv6 hostnames aren't supported for live browser tests.";
    }
    if (isIPAddress(url.hostname)) return "Methods 1–5 need an HTTPS DNS hostname, not an IP address: browsers omit DNS SNI for IP URLs.";
    hostname = url.hostname;
  } catch {
    return "Enter a valid authorized HTTPS target first.";
  }
  if (!isDNSHostname(decoy)) return "Enter a valid DNS hostname for the decoy SNI.";
  if (decoy.length !== hostname.length) return `The decoy must be exactly ${hostname.length} characters to match “${hostname}”.`;
  if (decoy.toLowerCase() === hostname.toLowerCase()) return "The decoy must be different from the target hostname.";
  return "";
}

function isDNSHostname(hostname: string) {
  return hostname.length >= 1 && hostname.length <= 253 && hostname.split(".").every(label =>
    label.length >= 1 && label.length <= 63 && /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/i.test(label),
  );
}

function isIPAddress(hostname: string) {
  return /^(?:\d{1,3}\.){3}\d{1,3}$/.test(hostname);
}
