package vpn

import "fmt"

func v2rayn() Adapter {
	return ProcessAdapter{Info: Provider{ID: "v2rayn", Name: "v2rayN", Binary: "v2rayN", Mode: "EXTERNAL CLIENT", Note: "Process detection only. No documented uniform external connect/disconnect API; use the client controls."}, Ext: ".json", Validator: func([]byte) error { return fmt.Errorf("import the underlying Xray/sing-box core profile instead") }}
}
