package experiment

func init() { registerBuilder(9, method09); scenarioObservers[9] = method09Resync }
func method09(c Config) []Spec {
	p := common(c)
	p.Seq = c.Seq + (uint32(c.Window) << c.Scale) + 1
	if c.Variant == 1 {
		p.Seq = c.Seq
	}
	if c.Variant == 2 {
		p.BadChecksum = true
	}
	if c.Variant == 3 {
		p.TTL = 1
	}
	return []Spec{p}
}

func method09Resync(c Config, scenario *ScenarioReport) any {
	state := "ESTABLISHED"
	expected := c.Seq
	transitions := []map[string]any{}
	for _, step := range scenario.Steps {
		if step.Phase == "post-handshake insertion" && step.WindowCheck == "OUTSIDE_OBSERVED_WINDOW" {
			transitions = append(transitions, map[string]any{"Packet": step.Packet, "From": state, "To": "RESYNC", "Rule": "Configured observer hypothesis enters RESYNC on this out-of-window insertion"})
			state = "RESYNC"
			expected = step.Seq + uint32(len(c.Payload))
		} else if step.Phase == "ordinary request control" && state == "RESYNC" {
			state = "DESYNCHRONIZED"
			transitions = append(transitions, map[string]any{"Packet": step.Packet, "From": "RESYNC", "To": state, "ObserverExpectedSequence": expected, "ObservedSequence": step.Seq})
		}
	}
	return map[string]any{"Policy": "Operator-defined RESYNC-on-out-of-window hypothesis", "Transitions": transitions, "FinalState": state, "ObserverExpectedSequence": expected, "EndpointStateMeasured": false}
}
