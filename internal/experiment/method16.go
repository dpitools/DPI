package experiment

func init() { registerBuilder(16, method16) }
func method16(c Config) []Spec {
	p := server(c)
	p.Ack += 100000
	q := server(c)
	q.Payload = []byte("X")
	if c.Variant == 1 {
		return []Spec{q, p}
	}
	return []Spec{p, q}
}
