//go:build !linux

package experiment

import (
	"context"
	"fmt"
	"net"
)

type BrowserTCPInterceptor struct{}

func StartBrowserTCPInterceptor(context.Context, Config) (*BrowserTCPInterceptor, error) {
	return nil, fmt.Errorf("browser TCP packet interception requires Linux")
}
func (*BrowserTCPInterceptor) Network() string                                 { return "tcp" }
func (*BrowserTCPInterceptor) ConfigureDialer(*net.Dialer)                     {}
func (*BrowserTCPInterceptor) Snapshot() ([]BrowserTCPAdapterReport, []string) { return nil, nil }
func (*BrowserTCPInterceptor) Close() error                                    { return nil }
