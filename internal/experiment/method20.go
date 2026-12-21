package experiment

func init() { registerBuilder(20, method20) }
func method20(c Config) []Spec {
	p := common(c)
	p.Payload = []byte("GET testing123")
	p.BadChecksum = true
	return []Spec{p}
}
