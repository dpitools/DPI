//go:build windows

package laboratory

import "os"

// Windows has no native namespace laboratory. These are used only by isolated
// file-validation tests; Verify reports the capability unavailable on Windows.
func validateStateOwner(os.FileInfo) error    { return nil }
func validateManifestOwner(os.FileInfo) error { return nil }
