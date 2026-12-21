package experiment

func init() { registerBuilder(22, method22) }
func method22(c Config) []Spec {
	p := common(c)
	p.Flags = "A"
	p.Payload = nil
	n := c.Variant
	if n < 8 || n > 10 {
		n = 9
	}
	out := []Spec{}
	for i := 0; i < n; i++ {
		out = append(out, p)
	}
	return out
}
