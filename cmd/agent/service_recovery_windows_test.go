//go:build windows

package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

type realRecoveringOps struct {
	serviceOperations
	peer     *scmPeer
	cancel   context.CancelFunc
	attempts int
}

func (o *realRecoveringOps) QueueInterval() time.Duration { return time.Millisecond }
func (o *realRecoveringOps) QueueOnce(ctx context.Context) error {
	o.attempts++
	e := o.serviceOperations.QueueOnce(ctx)
	if o.attempts == 1 {
		if !errors.Is(e, deviceclient.ErrOperationalLimited) {
			return managed.ErrState
		}
		o.peer.mu.Lock()
		o.peer.mode = ""
		o.peer.mu.Unlock()
	} else {
		o.cancel()
	}
	return e
}
func TestRealQueueConfigFailurePersistsFAndLoopRecovers(t *testing.T) {
	root, roots, peer := serviceFixture(t, true)
	store, e := managed.Open(t.Context(), root)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	ops, e := store.NewObservations(t.Context(), roots)
	if e != nil {
		t.Fatal(e)
	}
	defer ops.Close()
	peer.mu.Lock()
	peer.mode = "limited"
	peer.mu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	real := &realRecoveringOps{serviceOperations: ops, peer: peer, cancel: cancel}
	ticks := time.NewTicker(time.Millisecond)
	defer ticks.Stop()
	e = agentCycles(ctx, real, agentcontrol.Heartbeat{}, &cycleLog{}, make(chan time.Time), ticks.C, nil, nil)
	if !errors.Is(e, context.Canceled) || real.attempts != 2 {
		t.Fatal("transient config stopped service", e, real.attempts)
	}
	local, e := spool.Open(t.Context(), filepath.Join(root, "spool"), 101)
	if e != nil {
		t.Fatal(e)
	}
	defer local.Close()
	summary, e := local.SyncTelemetry(t.Context())
	if e != nil || summary == nil || summary.Cycles != "f" {
		t.Fatalf("failure missing: %+v %v", summary, e)
	}
	if e = local.Close(); e != nil {
		t.Fatal(e)
	}
	peer.mu.Lock()
	peer.mode = "foreign"
	peer.mu.Unlock()
	e = ops.QueueOnce(t.Context())
	if !errors.Is(e, deviceclient.ErrOperationalIdentity) || !fatalCycleError(e) {
		t.Fatal("foreign binding retried", e)
	}
}
