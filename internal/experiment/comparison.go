package experiment

import (
	"encoding/json"
	"medodpi/internal/protocol/differential"
	"time"
)

type ComparisonRecord struct {
	ID, ExperimentID string
	Created          time.Time
	differential.Report
	Artifact Artifact
}

// Assessment keeps software validation separate from application outcomes and
// field effectiveness. A disagreement records its exact fields and is not PASS.
type Assessment struct {
	Outcome, Level, Detail                 string
	BaselineCandidate                      differential.Report
	EndpointMeasured, ApplicationSucceeded bool
}

func compareObservations(label string, baseline, candidate any) differential.Report {
	result := func(profile string, value any) differential.Result {
		r := differential.NewResult(label, profile, "MedoDPI result comparator", 0)
		// Normalize through JSON so stored and in-memory observations compare
		// identically, including typed slices and optional fields.
		b, _ := json.Marshal(value)
		var normalized any
		_ = json.Unmarshal(b, &normalized)
		r.Normalized = normalized
		r.Finish(0, 0)
		return r
	}
	return differential.Compare(nil, result("baseline", baseline), result("candidate", candidate))
}

func assessAdvanced(baseline, candidate differential.Report, baseEndpoint, endpoint *EndpointObservation, cancelled bool) Assessment {
	a := Assessment{Outcome: "INCONCLUSIVE", Level: "PARSER", Detail: "Parser observations only; endpoint compatibility and field effectiveness remain unmeasured.", BaselineCandidate: compareObservations("PARSER_OBSERVATIONS", baseline.Results, candidate.Results)}
	if cancelled {
		a.Outcome = "CANCELLED"
		return a
	}
	if baseEndpoint != nil && endpoint != nil {
		a.EndpointMeasured = true
		a.Level = "LOCAL_ENDPOINT"
		if !baseEndpoint.ApplicationSucceeded {
			a.Outcome = "FAIL"
			a.Detail = "The local baseline failed; the candidate cannot establish compatibility."
			return a
		}
		if endpoint.ApplicationSucceeded {
			a.Outcome = "PASS"
			a.ApplicationSucceeded = true
			a.Detail = "The disposable endpoint returned the expected application response for this input and version."
			return a
		}
		if endpoint.Error != "" && endpoint.ResponseSHA256 == "" {
			a.Detail = "No complete candidate response; a timeout or transport error is inconclusive."
			return a
		}
		a.Outcome = "FAIL"
		a.Detail = "The measured disposable endpoint did not complete the expected application transaction."
		return a
	}
	if len(candidate.Results) == 0 {
		return a
	}
	for _, r := range candidate.Results {
		if len(r.Errors) > 0 {
			a.Outcome = "INVALID_INPUT"
			a.Detail = "At least one selected parser rejected the candidate; inspect its named errors and differences."
			return a
		}
		if !r.Complete {
			return a
		}
	}
	if len(candidate.Differences) == 0 {
		a.Outcome = "PASS"
		a.Detail = "Selected parsers completed and agreed on this input. This PASS applies only to parser agreement."
	}
	return a
}
