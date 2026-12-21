# Run guide verification

Date: December 5, 2026. Guide: `HOW TO RUN THIS APP.md`.

The document covers all 57 methods and 370 registered variants; names/labels match the two source registries. All 101 displayed PowerShell blocks parse in Windows PowerShell 5.1. All 120 method-recipe commands executed through the documented helper against a separate rebuilt backend and isolated data folder, returning matching method, variant and execution mode. Each packet/protocol recipe recorded one trial; Method 12 recorded its selection without packet trials. Intentional rejected specimens are preserved as observations.

The isolated database contains 127 runs including extra text-input/TCPResearch examples and a generated Ethernet PCAP import. The export example saved result JSON and downloaded an artifact whose SHA-256 matched its server record. The database integrity_check returned ok. Method 42 reported authenticated handshake, validated path, same-connection continuity and application continuity. No user history/data folder was used.

The initial verification harness encountered the existing script execution policy. Evaluating the script as pasted text required no policy change. Its first Markdown extractor then grouped indented fences incorrectly; correcting the extractor allowed all displayed blocks to parse. A final completeness assertion was adjusted to account for Method 12 selection intentionally having no packet trials. No application change was needed for these harness issues.

Scope: documented recipe commands in Windows simulation/offline/disposable-loopback mode, extra configuration/input/export examples and syntax/source review. This does not rerun all 370 variants, every setup/build/capture command, Ubuntu runtime, VPN lifecycle or field bypass tests.

Evidence: `guide-command-check-20261205-023419/runs.json`, `guide-command-check-20261205-023419/summary.json`, `guide-command-check-20261205-023419/powershell.log`, and `guide-command-check-20261205-023419/parse.ps1`.
