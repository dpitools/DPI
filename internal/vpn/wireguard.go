package vpn

import "runtime"

func wireguard() Adapter {
	binary := "wg-quick"
	if runtime.GOOS == "windows" {
		binary = "wireguard"
	}
	return ProcessAdapter{Info: Provider{ID: "wireguard", Name: "WireGuard", Binary: binary, Mode: "TUN", CanConnect: true, Note: "Requires installed native client and OS permission. No automatic elevation."}, Ext: ".conf", Validator: noHookProfile, Arguments: func(p string) []string {
		if runtime.GOOS == "windows" {
			return []string{"/installtunnelservice", p}
		}
		return []string{"up", p}
	}}
}
