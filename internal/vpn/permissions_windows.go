package vpn

import (
	"fmt"
	"golang.org/x/sys/windows"
	"medodpi/internal/platform"
	"os/exec"
)

func protect(path string) error { return platform.SecurePath(path) }
func stopProcess(c *exec.Cmd) error {
	if e := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(c.Process.Pid)); e != nil {
		return fmt.Errorf("cannot send a graceful signal to the owned process group; use its native client: %w", e)
	}
	return nil
}
