//go:build !linux

package method01

import (
	"context"
	"fmt"
	"medodpi/internal/capture"
)

func RunLive(context.Context, string, Settings, LiveRequest, *capture.Manager) (*LiveReport, error) {
	return nil, fmt.Errorf("controlled live Method 1 requires Linux")
}
