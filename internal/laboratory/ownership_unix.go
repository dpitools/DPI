//go:build !windows

package laboratory

import (
	"fmt"
	"os"
	"syscall"
)

func validateStateOwner(info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || info.Mode().Perm() != 0700 {
		return fmt.Errorf("laboratory state must be root-owned with mode 700")
	}
	return nil
}
func validateManifestOwner(info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("laboratory manifests must be root-owned and private")
	}
	return nil
}
