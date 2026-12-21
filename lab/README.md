# Controlled Linux laboratory

The helpers provision only `mdpi-client`, `mdpi-dpi`, `mdpi-server`, with workbook interfaces c0/m0/m1/s0 and private addresses 10.10.1.2, 10.10.1.1, 10.10.2.1, 10.10.2.2. There is no default route, NAT or connection to a physical host interface. The namespace prefix avoids replacing unrelated existing namespaces.

The web application does not elevate itself:

```bash
sudo bash lab/setup.sh
sudo bash lab/verify.sh
```

Do not run either operation on Windows and do not assume WSL2 compatibility. Run the helpers on native Ubuntu or a suitably configured Linux VM. They have not been runtime-tested on Linux in this environment.

## Baseline agent checkpoint

Build the agents using `scripts/build.sh`. Use a fresh random shared lab token of at least 32 characters. Export it only into the scoped agent processes, never into a public service or URL. In separate terminals:

```bash
# Set the same fresh random token in both shells, then:
sudo --preserve-env=MEDODPI_LAB_TOKEN ip netns exec mdpi-server ./bin/server-agent
sudo --preserve-env=MEDODPI_LAB_TOKEN ip netns exec mdpi-client ./bin/client-agent
```

The server binds only to 10.10.2.2:8080. Agents verify that their current network namespace is the configured role namespace. The client posts a fixed harmless marker and verifies the exact echoed bytes. There is no arbitrary destination or command-control API.

## Controlled live Method 1 probe

Build the two lab agents, then run the complete owned-lab sequence:

```bash
go build -o bin/client-agent ./cmd/client-agent
go build -o bin/server-agent ./cmd/server-agent
sudo bash lab/setup.sh
sudo bash lab/verify.sh
sudo bash lab/run-method1.sh
sudo bash lab/cleanup.sh
```

The runner starts and stops only the server agent it owns. The probe target and interface are fixed to the private lab (`10.10.2.2:8080`, `c0`). The result records the observed handshake/window values, whether the peer ACKed the probe, and whether the server returned the exact normal application bytes. It is a controlled live endpoint test only: the lab has no censorship appliance, so it does not measure DPI bypass or prove effectiveness on Direct or VPN Internet traffic. Do not run this agent outside the verified `mdpi-client` namespace.

For four observation points, use separate tcpdump sessions in the owned namespaces on c0, m0, m1 and s0, saving each PCAP independently. Stop agent/capture processes before cleanup:

```bash
sudo bash lab/cleanup.sh
```

The cleanup script requires complete private ownership manifests, validates namespace mount identities and temporary veth aliases, and preflights all busy namespaces before deleting any resource. It preserves capture files. Setup rollback also removes owned temporary veth endpoints still in the host namespace.

The helpers require `python3` and iproute2. `verify_topology.py` checks exact links, reciprocal peer namespace/interface indices, addresses, routes, policy rules and namespace-only IPv6 isolation. The helpers acquire an operation lock. Legacy owner-only state and replaced resources are refused for inspection; they are never automatically adopted. See `docs/laboratory/LAB_VERIFICATION.md` for actual fake-backend regression coverage and the remaining native Linux validation requirements.

**Open work:** automated four-point capture orchestration, the privileged helper protocol, NFQUEUE observers/transformers, real client/server method execution and per-trial endpoint comparison. The browser reports these gaps rather than enabling unsafe active experiments on ordinary network interfaces.
