package experiment

func init() { registerBuilder(23, method23) }
func method23(c Config) []Spec {
	p := server(c)
	p.Ack += 100000
	out := []Spec{}
	for i := 0; i < 9; i++ {
		out = append(out, p)
	}
	out = append(out, server(c))
	return out
}
