package experiment

func init() { registerBuilder(2, method02) }
func method02(c Config) []Spec {
	p := common(c)
	p.TTL = 1
	if c.Variant == 1 {
		p.TTL = 64
	}
	if c.Variant >= 2 {
		p.TTL = uint8(c.Variant)
	}
	return []Spec{p}
}
