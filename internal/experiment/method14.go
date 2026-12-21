package experiment

func init() { registerBuilder(14, method14) }
func method14(c Config) []Spec {
	p := server(c)
	p.Flags = "S"
	q := p
	q.Payload = []byte("X")
	return []Spec{p, q}
}
