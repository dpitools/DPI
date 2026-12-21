package method01

import (
	"fmt"
	"sort"
)

type Comparison struct {
	Matched, ClientOnly, ServerOnly, Reordered int
	OffsetMS                                   float64
	Alignment, Path, Evidence                  string
	Truncated                                  bool
}

// Compare needs explicit flow selection to avoid confusing NAT or unrelated
// connections. Offset estimation is timeline alignment, not clock calibration.
func Compare(client, server CaptureReport, clientFlow, serverFlow, path string, offset *float64) (Comparison, error) {
	r := Comparison{Path: path, Evidence: "OBSERVED capture differences; packet loss, routing, capture gaps and timing can explain differences. Iranian DPI causation remains UNVERIFIED.", Truncated: client.RowsTruncated || server.RowsTruncated}
	if clientFlow == "" || serverFlow == "" {
		return r, fmt.Errorf("select a flow ID in each capture; NAT tuples may differ")
	}
	if path != "DOMESTIC" && path != "INTERNATIONAL" && path != "UNKNOWN" {
		return r, fmt.Errorf("select DOMESTIC, INTERNATIONAL or UNKNOWN path")
	}
	key := func(p Row) string {
		return fmt.Sprintf("%d/%d/%d/%s", p.Sequence, p.Acknowledgment, p.Analysis.Length, p.Flags)
	}
	sr := map[string][]int{}
	var srows []Row
	for _, p := range server.Rows {
		if p.FlowID == serverFlow {
			srows = append(srows, p)
			sr[key(p)] = append(sr[key(p)], len(srows)-1)
		}
	}
	if len(srows) == 0 {
		return r, fmt.Errorf("server flow not found in retained analysis rows")
	}
	var offsets []float64
	last := -1
	clientCount := 0
	for _, p := range client.Rows {
		if p.FlowID != clientFlow {
			continue
		}
		clientCount++
		queue := sr[key(p)]
		if len(queue) == 0 {
			r.ClientOnly++
			continue
		}
		i := queue[0]
		sr[key(p)] = queue[1:]
		r.Matched++
		if i < last {
			r.Reordered++
		}
		last = i
		offsets = append(offsets, float64(srows[i].Timestamp.Sub(p.Timestamp).Microseconds())/1000)
	}
	if clientCount == 0 {
		return r, fmt.Errorf("client flow not found in retained analysis rows")
	}
	r.ServerOnly = len(srows) - r.Matched
	if offset != nil {
		r.OffsetMS = *offset
		r.Alignment = "Operator-supplied server-minus-client clock offset"
	} else if len(offsets) > 0 {
		sort.Float64s(offsets)
		r.OffsetMS = offsets[len(offsets)/2]
		r.Alignment = "INFERRED median matching-packet time difference; includes network delay, not a measured clock offset"
	} else {
		r.Alignment = "INSUFFICIENT_STATE: no matching packet metadata"
	}
	return r, nil
}
