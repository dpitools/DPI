//go:build !linux

package experiment

import (
	"context"
	"fmt"
)

func TransmitBrowserRawTCP(context.Context, RawTCPPlan, string) (int, error) {
	return 0, fmt.Errorf("Methods 1–5 browser packet insertion requires Linux")
}
