package vpn

import (
	"errors"
	"testing"
)

func TestParseDestinationRouteIncludesKernelSelection(t *testing.T) {
	result, err := parseDestinationRoute("198.51.100.8", []byte(`[{"type":"unicast","dst":"198.51.100.8","gateway":"192.0.2.1","dev":"wg0","prefsrc":"192.0.2.8","table":254,"metric":17,"scope":"global"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Target != "198.51.100.8" || result.Type != "unicast" || result.Interface != "wg0" || result.Gateway != "192.0.2.1" || result.Source != "192.0.2.8" || result.Table != "254" || result.Metric != 17 || result.Scope != "global" {
		t.Fatalf("route result lost kernel fields: %+v", result)
	}
	if result.Evidence == "" {
		t.Fatal("route result lacks an evidence limitation")
	}
}

func TestDestinationRouteRejectsNamesZonesAndCommandText(t *testing.T) {
	for _, target := range []string{"", "example.test", "fe80::1%eth0", "1.1.1.1;ip link", "--help"} {
		if _, err := LookupDestinationRoute(target); !errors.Is(err, ErrInvalidRouteTarget) {
			t.Fatalf("target %q was not rejected as a non-literal address: %v", target, err)
		}
	}
}
