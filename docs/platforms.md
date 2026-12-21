# Platform compatibility
| Feature | Ubuntu 24.04 | Windows 10/11 |
|---|---|---|
| Browser UI / Go / SQLite / PCAP / PCAPNG | Supported portable code | Supported portable code |
| Passive capture | dumpcap + libpcap + capture permissions | dumpcap + Npcap |
| Advanced dissection and filters | Optional TShark | Optional TShark |
| Linux namespace laboratory | Requires iproute2/nftables/ethtool and narrowly scoped privileges | Not available natively; use Ubuntu VM |
| Offline fixtures / emulator experiments | Portable, explicitly simulated | Portable, explicitly simulated |
| Verified current ISP evasion | Not measured | Not measured |

No WSL2 certification. Runtime Linux verification must be performed on Linux; cross-compilation is not runtime validation. Do not run the web service as root. No driver or system-permission changes occur automatically.
