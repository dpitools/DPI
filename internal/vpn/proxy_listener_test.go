package vpn

import "testing"

func TestLinuxProxyDiscoveryRequiresLoopbackAndKnownOwner(t *testing.T) {
	input := `LISTEN 0 4096 127.0.0.1:10808 0.0.0.0:* users:(("xray",pid=123,fd=3))
LISTEN 0 4096 0.0.0.0:10809 0.0.0.0:* users:(("xray",pid=123,fd=4))
LISTEN 0 4096 127.0.0.1:12345 0.0.0.0:* users:(("other",pid=999,fd=3))`
	rows := parseLinuxProxyListeners(input, map[int]string{123: "xray"})
	if len(rows) != 1 || rows[0].Endpoint != "127.0.0.1:10808" || rows[0].Protocol != "UNKNOWN" {
		t.Fatal(rows)
	}
}
