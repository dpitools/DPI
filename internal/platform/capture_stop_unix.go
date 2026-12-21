//go:build !windows

package platform

import("os";"os/exec";"time")

// Dumpcap flushes its last buffered packets on SIGINT. Killing it immediately
// can lose a short experiment's entire candidate while retaining its handshake.
func GracefulCaptureStop(c *exec.Cmd){
	c.Cancel=func()error{if c.Process==nil{return os.ErrProcessDone};return c.Process.Signal(os.Interrupt)}
	c.WaitDelay=2*time.Second
}
