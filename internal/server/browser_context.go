package server

import (
	"context"
	"net"
)

func contextClose(ctx context.Context, c net.Conn) func() bool {
	return context.AfterFunc(ctx, func() { _ = c.Close() })
}
