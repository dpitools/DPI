package vpn

func singbox() Adapter {
	return ProcessAdapter{Info: Provider{ID: "singbox", Name: "sing-box", Binary: "sing-box", Mode: "TUN / PROXY", CanConnect: true, Note: "TUN and proxy modes are distinct; routing requires observation."}, Ext: ".json", Validator: jsonProfile, Arguments: func(p string) []string { return []string{"run", "-c", p} }}
}
