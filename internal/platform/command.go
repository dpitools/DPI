package platform

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	hide(c)
	return c
}
func Find(name string) string {
	if p, e := exec.LookPath(name); e == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		for _, p := range []string{filepath.Join(os.Getenv("SystemRoot"), "System32", name), filepath.Join(os.Getenv("SystemRoot"), "System32", name+".exe"), filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", name)} {
			if info, e := os.Stat(p); e == nil && !info.IsDir() {
				return p
			}
		}

		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			for _, dir := range []string{"Wireshark", "WireGuard", "OpenVPN/bin", "sing-box", "Xray", "v2rayN"} {
				p := filepath.Join(root, dir, name+".exe")
				if _, e := os.Stat(p); e == nil {
					return p
				}
			}
		}
	}
	return ""
}
