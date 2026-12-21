package experiment

func init() { registerBuilder(1, method01) }
func method01(c Config) []Spec {
	p := common(c)
	p.Seq = c.Seq + (uint32(c.Window) << c.Scale)
	if c.Variant == 1 {
		p.Seq++
	}
	if c.Variant == 2 {
		p.Seq = c.Seq - uint32(len(p.Payload)) - 1
	}
	if c.Variant == 3 {
		p.Seq = c.Seq
	}
	return []Spec{p}
}
