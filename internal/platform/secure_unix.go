//go:build !windows

package platform

import "os"

func SecurePath(path string) error {
	mode := os.FileMode(0600)
	if info, e := os.Stat(path); e == nil && info.IsDir() {
		mode = 0700
	}
	return os.Chmod(path, mode)
}
