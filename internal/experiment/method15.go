package experiment

func init() {
	registerBuilder(15, method15)
	scenarioObservers[15] = func(c Config, r *ScenarioReport) any { return optionOrderObservation(r) }
}
func method15(c Config) []Spec {
	p := server(c)
	if c.Variant != 1 {
		p.Ack += 100000
	}
	if c.Variant >= 2 {
		p.Options = timestampLayout(c, (c.Variant-2)%4)
	}
	return []Spec{p}
}
