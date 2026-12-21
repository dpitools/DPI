package vpn

func openvpn() Adapter {
	return ProcessAdapter{Info: Provider{ID: "openvpn", Name: "OpenVPN", Binary: "openvpn", Mode: "TUN", CanConnect: true, Note: "Managed foreground process only; existing external sessions are never stopped."}, Ext: ".ovpn", Validator: openVPNProfile, Arguments: func(p string) []string {
		return []string{"--config", p, "--script-security", "0", "--auth-nocache", "--verb", "1"}
	}}
}
