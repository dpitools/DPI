package differential

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

const MaxInput = 1 << 20
const MaxDifferences = 512

type Boundary struct {
	Kind       string
	Start, End int
}
type ParseError struct {
	Offset  int
	Message string
}
type Result struct {
	Protocol, Profile, Implementation, Version string
	Complete                                   bool
	Boundaries                                 []Boundary
	Fields                                     map[string]any
	Normalized                                 any
	Unconsumed                                 int
	Errors                                     []ParseError
	Warnings                                   []string
	Evidence                                   string
}
type Profile struct {
	ID, Name, Implementation, Version, Standards, Framing, HostRule, Limitations string
	Protocols                                                                    []string
	Experimental                                                                 bool
}
type ParserProfile interface {
	Name() string
	Protocol() string
	Version() string
	Parse(context.Context, []byte) (Result, error)
}
type Difference struct {
	LeftProfile, RightProfile, Path string
	Left, Right                     any
}
type Report struct {
	ArtifactSHA256 string
	InputBytes     int
	Results        []Result
	Differences    []Difference
	Truncated      bool
	Evidence       string
}

func NewResult(protocol, profile, implementation string, n int) Result {
	return Result{Protocol: protocol, Profile: profile, Implementation: implementation, Version: "1", Fields: map[string]any{}, Boundaries: []Boundary{}, Errors: []ParseError{}, Warnings: []string{}, Unconsumed: n, Evidence: "Offline parser observation only; endpoint acceptance and censor equivalence are not established"}
}
func (r *Result) Error(offset int, message string) {
	r.Errors = append(r.Errors, ParseError{offset, message})
	r.Complete = false
}
func (r *Result) Finish(consumed, input int) {
	r.Unconsumed = max(0, input-consumed)
	r.Complete = len(r.Errors) == 0 && r.Unconsumed == 0
}
func Compare(input []byte, results ...Result) Report {
	sum := sha256.Sum256(input)
	r := Report{ArtifactSHA256: hex.EncodeToString(sum[:]), InputBytes: len(input), Results: results, Differences: []Difference{}, Evidence: "Comparison of named parser implementations/models; original artifact is unchanged. No endpoint or field result is inferred"}
	for i := 0; i < len(results); i++ {
		for j := i + 1; j < len(results); j++ {
			left, right := comparable(results[i]), comparable(results[j])
			compareValues(&r, results[i].Profile, results[j].Profile, "$", left, right)
		}
	}
	return r
}
func Run(ctx context.Context, input []byte, profiles ...ParserProfile) (Report, error) {
	if len(input) > MaxInput {
		return Report{}, fmt.Errorf("artifact exceeds 1 MiB")
	}
	if len(profiles) > 8 {
		return Report{}, fmt.Errorf("at most eight parser profiles")
	}
	results := make([]Result, 0, len(profiles))
	for _, p := range profiles {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		result, err := p.Parse(ctx, input)
		if err != nil {
			return Report{}, err
		}
		results = append(results, result)
	}
	return Compare(input, results...), nil
}
func comparable(r Result) any {
	fields := any(r.Fields)
	if r.Normalized != nil {
		fields = r.Normalized
	}
	b, _ := json.Marshal(map[string]any{"Protocol": r.Protocol, "Complete": r.Complete, "Boundaries": r.Boundaries, "Fields": fields, "Unconsumed": r.Unconsumed, "Errors": r.Errors})
	var value any
	_ = json.Unmarshal(b, &value)
	return value
}
func compareValues(r *Report, leftProfile, rightProfile, path string, left, right any) {
	if reflect.DeepEqual(left, right) {
		return
	}
	if len(r.Differences) >= MaxDifferences {
		r.Truncated = true
		return
	}
	lm, lok := left.(map[string]any)
	rm, rok := right.(map[string]any)
	if lok && rok {
		seen := map[string]bool{}
		for k := range lm {
			seen[k] = true
		}
		for k := range rm {
			seen[k] = true
		}
		keys := make([]string, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			compareValues(r, leftProfile, rightProfile, path+"."+k, lm[k], rm[k])
		}
		return
	}
	la, lok := left.([]any)
	ra, rok := right.([]any)
	if lok && rok && len(la) == len(ra) {
		for i := range la {
			compareValues(r, leftProfile, rightProfile, fmt.Sprintf("%s[%d]", path, i), la[i], ra[i])
		}
		return
	}
	r.Differences = append(r.Differences, Difference{leftProfile, rightProfile, path, left, right})
}
