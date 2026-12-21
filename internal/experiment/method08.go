package experiment

func init() { registerBuilder(8, method08); scenarioObservers[8] = method08Observers }
func method08(c Config) []Spec {
	p := common(c)
	p.Flags = "S"
	p.Seq = 700000
	p.Ack = 0
	p.Payload = nil
	return []Spec{p}
}

// These are named synthetic policies, not inferred country-specific censors.
func method08Observers(c Config, scenario *ScenarioReport) any {
	sequences := []uint32{}
	for _, step := range scenario.Steps {
		if step.Flags == "S" && step.Source == "10.10.1.2" {
			sequences = append(sequences, step.Seq)
		}
	}
	if len(sequences) == 0 {
		return map[string]any{"State": "INCONCLUSIVE", "Reason": "No client SYN was observed"}
	}
	first, latest := sequences[0], sequences[len(sequences)-1]
	return map[string]any{"ObservedClientISNs": sequences, "FirstSYNWins": map[string]any{"InitialSequence": first, "NextSequence": first + 1}, "RefreshOnSYN": map[string]any{"InitialSequence": latest, "NextSequence": latest + 1}, "HypothesesDisagree": first != latest, "EndpointTCBMeasured": false}
}
