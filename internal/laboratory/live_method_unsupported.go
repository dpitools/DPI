//go:build !linux

package laboratory

import "errors"

func RunLiveMethod1(string) (LiveMethodResult, error) {
	return LiveMethodResult{Method: 1, Execution: "UNSUPPORTED"}, errors.New("live Method 1 lab execution requires Linux network namespaces")
}
