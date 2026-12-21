package laboratory

import (
	"fmt"
	"os"
	"runtime"
)

func VerifyAgentRole(role string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("controlled laboratory agents require Linux network namespaces")
	}
	if role != "client" && role != "server" {
		return fmt.Errorf("unknown agent role")
	}
	if _, e := readOwnedLab(labState); e != nil {
		return fmt.Errorf("owned laboratory verification failed: %w", e)
	}
	current, e := os.Stat("/proc/self/ns/net")
	if e != nil {
		return e
	}
	expected, e := os.Stat("/var/run/netns/mdpi-" + role)
	if e != nil {
		return fmt.Errorf("configured namespace is missing")
	}
	if !os.SameFile(current, expected) {
		return fmt.Errorf("agent must run inside mdpi-%s, never the host namespace", role)
	}
	return nil
}
