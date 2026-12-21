package experiment

func init() { registerBuilder(21, method21) }
func method21(c Config) []Spec {
	p := common(c)
	p.Flags = "F"
	p.Payload = nil
	n := c.Variant
	if n < 1 || n > 3 {
		n = 2
	}
	out := []Spec{}
	for i := 0; i < n; i++ {
		out = append(out, p)
	}
	return out
}
