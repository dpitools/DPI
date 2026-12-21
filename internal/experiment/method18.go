package experiment

func init() { registerBuilder(18, method18) }
func method18(c Config) []Spec {
	p := server(c)
	p.Payload = []byte("LAB")
	n := c.Variant
	if n < 1 || n > 3 {
		n = 3
	}
	out := []Spec{}
	for i := 0; i < n; i++ {
		out = append(out, p)
	}
	return out
}
