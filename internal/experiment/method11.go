package experiment

func init() { registerBuilder(11, method11); scenarioObservers[11] = method11Reversal }
func method11(c Config) []Spec {
	p := common(c)
	p.Flags = "SA"
	p.Seq = 700000
	p.Payload = nil
	q := p
	q.Flags = "R"
	q.BadChecksum = true
	return []Spec{p, q}
}

func method11Reversal(c Config, scenario *ScenarioReport) any {
	oldClient, reversedClient := "", ""
	oldState := "NO_TCB"
	for _, step := range scenario.Steps {
		if step.Phase == "pre-handshake reversal hypothesis" && step.Flags == "SA" {
			reversedClient = step.Destination
		}
		if step.Phase == "genuine handshake" && step.Flags == "S" {
			oldClient = step.Source
			oldState = "ESTABLISHED_HYPOTHESIS"
		}
		if step.Phase == "post-handshake reset insertion" && step.Flags == "R" {
			oldState = "TCB_REMOVED_BY_PERMISSIVE_RST_RULE"
		}
	}
	return map[string]any{"SYNOnlyObserver": map[string]any{"AssumedClient": oldClient, "State": oldState}, "SYNACKCreatesAndPinsDirection": map[string]any{"AssumedClient": reversedClient, "DirectionReversed": reversedClient != "" && reversedClient != oldClient}, "IntegrityModelFlows": scenario.IntegrityModel.Flows, "Evidence": "Named synthetic observer policies; no country-specific censor or kernel state is inferred"}
}
