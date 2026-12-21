//go:build !linux

package experiment

import (
	"context"
	"fmt"
)

func runRawTCPLocal(context.Context, Config) (*EndpointObservation, *EndpointObservation, error) {
	return nil, nil, fmt.Errorf("raw TCP execution requires Linux")
}
