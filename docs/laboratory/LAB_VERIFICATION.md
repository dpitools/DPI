# Laboratory verification and B18 repair

The Linux helper changes are implemented; native Linux namespace execution remains **BLOCKED** in this Windows environment. WSL discovery returned `Wsl/E_ACCESSDENIED`. No host route, firewall, offload setting, VPN connection or actual namespace was changed during these tests.

B18 originally had two confirmed failure paths: setup could leave a host-side veth pair when a later operation failed, and cleanup could delete earlier namespaces before discovering a busy later namespace. Setup also did not reserve temporary host interface names before mutation.

The helpers now share `lab/common.sh`. They acquire an operation lock, require a private ownership state directory, and record each successfully created namespace by mount inode and each temporary veth by interface index and a random ownership alias. Setup preflights all namespace and temporary host names before mutation. EXIT/INT/TERM rollback uses only the recorded resources, including veth endpoints still in the host namespace. Cleanup preflights every recorded existing namespace's identity and process list, then every host-link identity, before its first deletion. Resource replacement or incomplete ownership information causes refusal. A second process check immediately precedes each namespace deletion. Privileged external processes can still race a helper; no Linux primitive makes a multi-namespace deletion transaction atomic.

The read-only `lab/verify_topology.py` validates:

- Exactly client/DPI/server ownership manifests and the same namespace mount inodes.
- Only loopback plus c0/m0/m1/s0 in their respective namespaces.
- veth type, UP flags, no bridge/master, and matching random ownership aliases.
- Reciprocal peer interface indices and assigned peer namespace IDs.
- Exact expected IPv4 addresses, connected routes and client/server cross-subnet routes.
- No default routes for IPv4 or IPv6; no IPv6 addresses/routes; disabled IPv6 inside the newly created namespaces.
- Default-only policy routing rules and no additional policy routing tables.
- IPv4 forwarding enabled in the DPI/router namespace.

The scripts change IPv6/offload settings only inside the newly created namespaces. They do not modify host-wide IPv6 or offload settings. The root browser service remains unnecessary: run the narrowly scoped helpers separately with sudo. `python3`, iproute2 and ordinary POSIX coreutils are required. Optional ethtool offload commands are best effort and do not claim independent wire-capture validation.

The Go capability snapshot now validates owner/token/manifest/ready content, private root ownership on Unix, exact owned interface names/types/aliases, and both IPv4 and IPv6 default routes. It deliberately retains `Verified=false`: a browser snapshot does not prove firewall/NFQUEUE readiness or actual endpoint connectivity. Agents require the complete validated ownership state before comparing their current network namespace with the expected role mount.

Legacy labs with only the earlier `owner` marker are refused by these helpers. Their resources are preserved for privileged inspection and migration; the application does not infer ownership or automatically delete them. Stale helper locks likewise require inspection after an uncatchable interruption such as SIGKILL.

Automated tests copy the helpers into disposable directories and run them with a deterministic fake `ip` backend under Git Bash. The backend records commands and models links/namespaces/routes without invoking an OS networking API. The copied scripts replace their fixed state/mount paths and root precondition. On Windows only, test shims provide deterministic POSIX inode/mode/owner metadata because sandbox-managed NTFS does not implement these chmod semantics. Thus the tests verify control flow, rollback, identity checks and topology rejection, while real root permissions, kernel veth peer behavior, iproute2 JSON compatibility, IPv6 disabling and Linux runtime behavior remain unvalidated here.

Regression coverage includes second-veth setup failure, failure before first namespace move, preservation of an unrelated host link, refusal of pre-existing temporary names, all-namespace busy preflight, replaced namespace identity, wrong peer linkage and IPv6 escape-route rejection. Go tests also cover malformed/incomplete manifests, IPv6 default detection, unsupported Windows capability and truthful unverified status.

Actual controlled endpoint connectivity, independent four-point packet captures, firewall/NFQUEUE hooks and active method execution still require a native Ubuntu or Linux VM validation run.


Final recorded helper run: `go test -count=1 -json ./internal/laboratory` passed all eight test functions in 50.314 seconds; machine-readable evidence is `helper-test-results.jsonl`. The final fake harness uses deterministic namespace inodes on Windows, so NTFS inode formatting cannot bypass or destabilize identity-check tests. Windows and Linux-target `go vet` passed; `go test -c` cross-compiled a Linux laboratory test executable. The Linux executable was not run.
