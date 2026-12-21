//go:build !linux

package vpntransport

import (
	"context"
	"fmt"
	"net"
)

func startPlatform(context.Context, Config, net.IP, func(func(*Status))) (Status, func() error, error) {
	return Status{}, nil, fmt.Errorf("outer VPN transport interception requires Linux NFQUEUE")
}
