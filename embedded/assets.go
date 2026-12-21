package embedded

import "embed"

//go:embed all:frontend
var Assets embed.FS
