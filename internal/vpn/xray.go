package vpn

func xray() Adapter {
	return ProcessAdapter{Info: Provider{ID: "xray", Name: "Xray-core", Binary: "xray", Mode: "TUN / PROXY", CanConnect: true, Note: "Only explicitly managed imported configurations; TUN depends on installed core capabilities."}, Ext: ".json", Validator: jsonProfile, Arguments: func(p string) []string { return []string{"run", "-config", p} }}
}
func v2ray() Adapter {
	return ProcessAdapter{Info: Provider{ID: "v2ray", Name: "V2Fly / V2Ray", Binary: "v2ray", Mode: "PROXY", CanConnect: true, Note: "Core CLI compatibility depends on installed version."}, Ext: ".json", Validator: jsonProfile, Arguments: func(p string) []string { return []string{"run", "-c", p} }}
}
