//go:build linux

package server

import (
	"context"
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
	"medodpi/internal/vpn"
)

func bindBrowserInterface(dialer *net.Dialer, iface string) error {
	return bindBrowserInterfaceWithOptions(dialer, iface, false)
}

func bindBrowserInterfaceWithOptions(dialer *net.Dialer, iface string, allowLoopbackReceive bool) error {
	dev, err := net.InterfaceByName(iface)
	if err != nil {
		return fmt.Errorf("bind outbound interface %q: %w", iface, err)
	}
	var sourceIP [4]byte
	hasSourceIP := false
	if addrs, addrErr := dev.Addrs(); addrErr == nil {
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP.To4()
			case *net.IPAddr:
				ip = v.IP.To4()
			}
			if ip != nil && !ip.IsLoopback() {
				copy(sourceIP[:], ip)
				hasSourceIP = true
				break
			}
		}
	}
	oldContext, old := dialer.ControlContext, dialer.Control
	dialer.ControlContext = func(ctx context.Context, network, address string, rc syscall.RawConn) error {
		if oldContext != nil {
			if err := oldContext(ctx, network, address, rc); err != nil {
				return err
			}
		} else if old != nil {
			if err := old(network, address, rc); err != nil {
				return err
			}
		}
		bindDevice := true
		if allowLoopbackReceive {
			// Multi-packet receiver methods inject preceding inbound packets via lo.
			// Setting SO_BINDTODEVICE pins sk_bound_dev_if to iface, which causes the
			// Linux TCP socket lookup to silently drop every lo-injected packet.
			// When iface already owns the kernel route to address, binding only the
			// interface's source IP keeps egress on iface while allowing lo delivery.
			host, _, splitErr := net.SplitHostPort(address)
			if splitErr != nil {
				host = address
			}
			route, routeErr := vpn.LookupDestinationRoute(host)
			if routeErr == nil && route.Interface == iface {
				bindDevice = false
			} else {
				return fmt.Errorf("multi-packet receiver method requires %q to be the active kernel route to %s (SO_BINDTODEVICE blocks local loopback injection)", iface, host)
			}
		}
		var inner error
		if err := rc.Control(func(fd uintptr) {
			if bindDevice {
				inner = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface)
			}
			if inner == nil && hasSourceIP {
				if err := unix.Bind(int(fd), &unix.SockaddrInet4{Addr: sourceIP}); err != nil && !bindDevice {
					inner = fmt.Errorf("bind source IP on %q: %w", iface, err)
				}
			}
		}); err != nil {
			return err
		}
		return inner
	}
	dialer.Control = nil
	return nil
}
