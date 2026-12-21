package experiment

func init() { registerBuilder(10, method10); scenarioObservers[10] = method10Teardown }
func method10(c Config) []Spec {
	p := common(c)
	p.Flags = "R"
	p.Payload = nil
	p.BadChecksum = true
	return []Spec{p}
}

func method10Teardown(c Config, scenario *ScenarioReport) any {
	permissive, integrity := "ESTABLISHED", "ESTABLISHED"
	for _, step := range scenario.Steps {
		if step.Phase == "post-handshake insertion" && step.Flags == "R" {
			permissive = "TCB_REMOVED"
		}
	}
	for _, flow := range scenario.IntegrityModel.Flows {
		if flow.Resets > 0 {
			integrity = "RESET_OBSERVED"
		}
	}
	return map[string]any{"PermissiveRSTDeletesState": permissive, "ChecksumAndTTLModel": integrity, "ActualApplicationDelivery": "NOT_MEASURED"}
}
