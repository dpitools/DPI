//go:build !linux

package browser

import (
	"context"
	"fmt"
)

func run(context.Context, LaunchConfig) (Result, error) {
	return Result{}, fmt.Errorf("browser live testing currently requires Linux")
}
