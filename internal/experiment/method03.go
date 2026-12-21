package experiment

func init() { registerBuilder(3, method03) }
func method03(c Config) []Spec {
	p := common(c)
	p.BadChecksum = c.Variant != 1
	if c.Variant == 2 {
		p.BadChecksum = false
		p.BadIPChecksum = true
	}
	return []Spec{p}
}
