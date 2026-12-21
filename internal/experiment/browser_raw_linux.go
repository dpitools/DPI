//go:build linux

package experiment

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"golang.org/x/sys/unix"
)

// TransmitBrowserRawTCP sends the already validated candidate packets for an
// authorized browser connection. The raw socket is scoped to the selected
// route interface when one was supplied and never changes kernel routing.
func TransmitBrowserRawTCP(ctx context.Context, plan RawTCPPlan, iface string) (int, error) {
	if !plan.ExternalTarget || len(plan.Packets) == 0 {
		return 0, fmt.Errorf("browser raw plan is not eligible for transmission")
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.IPPROTO_RAW)
	if err != nil {
		return 0, fmt.Errorf("raw socket permission: %w", err)
	}
	defer unix.Close(fd)
	if iface != "" && iface != "any" {
		if err = unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface); err != nil {
			return 0, err
		}
	}
	if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_HDRINCL, 1); err != nil {
		return 0, err
	}
	host, portText, err := net.SplitHostPort(plan.Server)
	if err != nil {
		return 0, err
	}
	addr := net.ParseIP(host).To4()
	if addr == nil {
		return 0, fmt.Errorf("raw browser method requires an IPv4 destination")
	}
	var ip [4]byte
	copy(ip[:], addr)
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid destination port")
	}
	sent := 0
	for _, raw := range plan.Packets {
		select {
		case <-ctx.Done():
			return sent, ctx.Err()
		default:
		}
		if err = unix.Sendto(fd, raw, 0, &unix.SockaddrInet4{Port: port, Addr: ip}); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}
