//go:build windows

package platform
import "os/exec"
func GracefulCaptureStop(*exec.Cmd){}
