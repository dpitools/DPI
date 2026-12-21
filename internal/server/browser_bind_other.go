//go:build !linux

package server

import (
	"fmt"
	"net"
)

func bindBrowserInterface(_ *net.Dialer, _ string) error {
	return fmt.Errorf("browser VPN tunnel binding requires Linux")
}

func bindBrowserInterfaceWithOptions(_ *net.Dialer, _ string, _ bool) error {
	return fmt.Errorf("browser VPN tunnel binding requires Linux")
}
