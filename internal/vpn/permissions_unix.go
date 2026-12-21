//go:build !windows

package vpn

import (
	"medodpi/internal/platform"
	"os/exec"
	"syscall"
)

func protect(path string) error     { return platform.SecurePath(path) }
func stopProcess(c *exec.Cmd) error { return c.Process.Signal(syscall.SIGTERM) }
