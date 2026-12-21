package experiment

func NegativeTests() []map[string]any {
	return []map[string]any{negativeECN(), negativeSessionID(), negativeTFO(), negativeQUIC(), negativePAWS()}
}
func negativeResult(name, observation string, ok bool) map[string]any {
	status := "FAIL"
	if ok {
		status = "PASS"
	}
	return map[string]any{"Name": name, "Status": "UNSUPPORTED_CLAIM", "Conformance": status, "Observation": observation, "Evidence": "Offline structural/mathematical conformance only; endpoint acceptance and censorship effectiveness are unmeasured"}
}
