# Controlled laboratory architecture

The owned namespaces are `mdpi-client`, `mdpi-dpi` and `mdpi-server`. Workbook interfaces remain c0/m0/m1/s0 and addresses10.10.1.2/24,10.10.1.1/24,10.10.2.1/24,10.10.2.2/24. Traffic must cross the router. No production VPN tunnel, host route, bridge or public-facing path is part of an experiment.

The repository intentionally prefixes names and uses explicit private-subnet routes instead of the workbook's unprefixed default-route examples. This preserves the topology while avoiding replacement of unrelated namespaces and limiting accidental paths. The original workbook is a historical recipe, not authorization to modify host routing.

Narrow helpers are in `lab/`; role-checked agents are in `cmd/client-agent` and `cmd/server-agent`. The baseline client/server exchange a fixed authenticated marker. It is not complete method orchestration or NFQUEUE response transformation. Independent c0,m0,m1,s0 captures and endpoint byte logs remain required for a live method result.

Disposable loopback HTTP/DNS/TLS adapters are a separate portable validation environment. They can establish parser/endpoint behavior locally; they do not prove routed namespace/censor behavior.
