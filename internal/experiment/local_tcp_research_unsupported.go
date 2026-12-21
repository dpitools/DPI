//go:build !linux

package experiment

import (
	"context"
	"fmt"
)

func runLinuxTCPResearchLocal(context.Context, Config) (*EndpointObservation, *EndpointObservation, error) {
	return nil, nil, fmt.Errorf("live TCP research adapters require Linux")
}
