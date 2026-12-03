package setupelevation

import (
	"context"
	"errors"
	"sync"
)

var ErrAlreadyRunning = errors.New("original graphical installer is already active")
var ErrRequirements = errors.New("Windows or .NET Framework prerequisite unconfirmed")

type coordinatorNative interface{ close() error }

// Coordinator lives ONLY with this original installer process. No service,
// auto-start, timeout restart, durable IPC credential or identity reset.
type Coordinator struct {
	mu             sync.Mutex
	paused, closed bool
	requests       chan struct{}
	stop           context.CancelFunc
	done           chan struct{}
	native         coordinatorNative
	err            error
}

func (a *Admission) Coordinator(ctx context.Context) (*Coordinator, bool, error) {
	if a == nil || !a.RunHere || a.Hold || a.source.recheck() != nil || ctx == nil || ctx.Err() != nil {
		return nil, false, ErrElevation
	}
	return nativeCoordinator(ctx, a.source)
}

// WaitResume preserves the original stage/job/source while the UI is paused.
// Only another admitted invocation of THIS original distribution may request
// continuation; the real Lease.Next still performs its own fresh native proof.
func (c *Coordinator) WaitResume(ctx context.Context) error {
	if c == nil || ctx == nil {
		return ErrElevation
	}
	c.mu.Lock()
	if c.closed || c.err != nil {
		c.mu.Unlock()
		return ErrElevation
	}
	c.paused = true
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return ErrElevation
	case <-c.done:
		return ErrElevation
	case <-c.requests:
		return nil
	}
}
func (c *Coordinator) Close() error {
	if c == nil {
		return ErrElevation
	}
	c.mu.Lock()
	if c.closed {
		err := c.err
		c.mu.Unlock()
		return err
	}
	c.closed = true
	c.stop()
	c.mu.Unlock()
	<-c.done
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.native.close() != nil {
		c.err = ErrElevation
		uncertain.Store(c, c)
	}
	return c.err
}
