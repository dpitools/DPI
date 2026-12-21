# Platform capabilities

The maintained capability table is [PLATFORM_CAPABILITY_MATRIX.md](../PLATFORM_CAPABILITY_MATRIX.md).

Offline protocol parsers, comparisons and generated artifacts are portable Go code. A Windows executable and a Linux cross-build do not prove Ubuntu runtime behavior. Npcap/dumpcap capture depends on actual installation and permissions. Linux namespaces, veth and NFQUEUE require native kernel/tools and a narrow privileged helper. Method42 active migration remains unavailable without its real transport/peer dependencies.

The server capability API and experiment compatibility API are runtime truth; browser modes must reflect those responses.
