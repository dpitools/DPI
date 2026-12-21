package platform

import (
	"bytes"
	"sync"
)

// LimitedBuffer drains subprocess diagnostics without unbounded growth.
type LimitedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *LimitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	remaining := 65536 - b.buf.Len()
	if remaining > 0 {
		b.buf.Write(p[:min(n, remaining)])
	}
	return n, nil
}
func (b *LimitedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }
