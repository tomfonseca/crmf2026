package salesingest

import (
	"context"
	"sync"
	"sync/atomic"
)

var hotApplications atomic.Int64
var coldPriority struct {
	sync.Mutex
	cancel context.CancelFunc
}

// A hot arrival preempts the local cold transaction. Cancellation rolls it back
// before hot takes the store lock; raw bytes and the durable queue remain intact.
func beginHot() func() {
	hotApplications.Add(1)
	coldPriority.Lock()
	if coldPriority.cancel != nil {
		coldPriority.cancel()
	}
	coldPriority.Unlock()
	return func() { hotApplications.Add(-1) }
}
func startCold(parent context.Context) (context.Context, func(), bool) {
	coldPriority.Lock()
	defer coldPriority.Unlock()
	if hotApplications.Load() != 0 || coldPriority.cancel != nil {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(parent)
	coldPriority.cancel = cancel
	return ctx, func() { coldPriority.Lock(); coldPriority.cancel = nil; coldPriority.Unlock(); cancel() }, true
}
