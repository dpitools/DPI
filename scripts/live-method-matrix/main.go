// Generate the status matrix from the authoritative registry and actual adapter
// preflight. Adapter existence is deliberately distinct from laboratory proof.
package main

import (
	"encoding/json"
	"fmt"
	"medodpi/internal/experiment"
	"os"
	"strings"
)

func main() {
	fmt.Println("# Live method matrix — 57 existing registry entries")
	fmt.Println()
	fmt.Println("Generated with `go run ./scripts/live-method-matrix`. Browser/VPN coverage is assessed separately from controlled protocol-agent adapters. All native regression tests pass; this does not establish live integration coverage.")
	fmt.Println()
	fmt.Println("| ID | Exact registered name | Native mode | LIVE entry | Browser compatibility | VPN compatibility | Live observation / active execution | Eight stages | Integration test / evidence | Limitation |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|")
	for _, m := range experiment.Methods() {
		wire, browser := []string{}, []string{}
		for v := range m.Variants {
			c := experiment.Config{Method: m.ID, Variant: v}
			if len(experiment.LiveRequirements(c)) == 0 {
				wire = append(wire, fmt.Sprint(v))
			}
			if len(experiment.BrowserMethodRequirements(c)) == 0 {
				browser = append(browser, fmt.Sprint(v))
			}
		}
		browserStatus := "MISSING_REQUIREMENTS"
		vpnStatus := "MISSING_REQUIREMENTS"
		active := "MISSING_REQUIREMENTS"
		stages := "BLOCKED"
		test := "NOT_TESTED"
		limitation := "No registered live wire adapter; native analysis preserved"
		if len(wire) > 0 {
			active = "Controlled protocol-agent adapter, variants " + strings.Join(wire, ",")
			stages = "Backend implemented; NOT_TESTED per variant"
			limitation = "Protocol-agent execution is not browser traffic or a verified VPN test"
		}
		if len(browser) > 0 {
			browserStatus = "Implemented variants " + strings.Join(browser, ",")
			vpnStatus = "HTTP/SOCKS5 proxy chaining implemented; NOT_TESTED"
			limitation = "TCP HTTPS CONNECT only; no QUIC, Firefox BiDi or inline TUN adapter; VPN egress unverified"
		}
		if m.ID == 37 {
			browserStatus = "BROWSER_VERIFIED: variant 1, owned local HTTPS"
			stages = "VERIFIED: eight stages, direct variant 1"
			test = "[Local browser report and original/result PCAPs](evidence/browser-method37-direct.json)"
		}
		if m.ID == 39 {
			test = "PARTIALLY_VERIFIED: actual Chromium SNI split; full capture pipeline variants NOT_TESTED"
		}
		if m.ID == 38 {
			test = "PARTIALLY_VERIFIED: actual Chromium record-version control; other variants NOT_TESTED"
		}
		if raw, err := os.ReadFile(fmt.Sprintf("docs/qa/linux-medodpi/evidence/raw-method%02d-variant0.json", m.ID)); err == nil {
			var result experiment.Result
			if json.Unmarshal(raw, &result) == nil && result.Live != nil && result.Live.Outcome.Validated == "METHOD_OPERATION_OBSERVED" {
				test = fmt.Sprintf("[Local variant-0 captured operation](evidence/raw-method%02d-variant0.json); other variants NOT_TESTED", m.ID)
				stages = "PARTIALLY_VERIFIED: local variant 0; no browser/VPN validation"
			}
		}
		fmt.Printf("| %02d | %s | %s | Implemented | %s | %s | %s | %s | %s | %s |\n", m.ID, strings.ReplaceAll(m.Name, "|", "/"), strings.Join(m.TestModes, ", "), browserStatus, vpnStatus, active, stages, test, limitation)
	}
}
