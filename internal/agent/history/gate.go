// Package history owns the independent, receipt-driven cold worker.
package history

import (
	"context"
	"sync"
)

// Gate admits one cold read only between hot cycles. Hot cancels an active cold
// read before waiting for its SELECT/rollback to quiesce. No cold network I/O is
// inside this gate. New cold work cannot pass a waiting hot caller.
type Gate struct {
	mu      sync.Mutex
	hot     int
	cold    context.CancelFunc
	done    chan struct{}
	changed chan struct{}
}

func (g *Gate) signal() {
	if g.changed != nil {
		close(g.changed)
	}
	g.changed = make(chan struct{})
}
func (g *Gate) Hot(ctx context.Context) (func(), error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	g.mu.Lock()
	g.hot++
	g.signal()
	for g.cold != nil || g.done != nil {
		if g.cold != nil {
			g.cold()
		}
		changed := g.changed
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			g.mu.Lock()
			g.hot--
			g.signal()
			g.mu.Unlock()
			return nil, ctx.Err()
		case <-changed:
		}
		g.mu.Lock()
	}
	if e := ctx.Err(); e != nil {
		g.hot--
		g.signal()
		g.mu.Unlock()
		return nil, e
	}
	g.done = make(chan struct{})
	g.mu.Unlock()
	return func() { g.mu.Lock(); g.done = nil; g.hot--; g.signal(); g.mu.Unlock() }, nil
}
func (g *Gate) Cold(ctx context.Context) (context.Context, func(), bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.hot > 0 || g.cold != nil || g.done != nil || ctx.Err() != nil {
		return nil, nil, false
	}
	child, cancel := context.WithCancel(ctx)
	g.cold = cancel
	return child, func() { cancel(); g.mu.Lock(); g.cold = nil; g.signal(); g.mu.Unlock() }, true
}
