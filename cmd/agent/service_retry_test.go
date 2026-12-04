package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/deltasync"
	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

type recoveringOps struct {
	*cycleOps
	attempts int
	cancel   context.CancelFunc
}

func (o *recoveringOps) QueueInterval() time.Duration { return time.Millisecond }
func (o *recoveringOps) QueueOnce(context.Context) error {
	o.attempts++
	if o.attempts == 1 {
		return errors.New("ERP detail must never enter logs")
	}
	o.cancel()
	return nil
}
func TestTransientCycleFailureDoesNotExitLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ops := &recoveringOps{cycleOps: &cycleOps{calls: make(chan string, 8)}, cancel: cancel}
	logs := &cycleLog{}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	err := agentCycles(ctx, ops, agentcontrol.Heartbeat{}, logs, make(chan time.Time), ticker.C, nil, nil)
	if !errors.Is(err, context.Canceled) || ops.attempts != 2 {
		t.Fatal(err, ops.attempts)
	}
	if len(logs.events) < 4 || logs.events[0] != runlog.CycleStarted || logs.events[1] != runlog.CycleFailed || logs.events[3] != runlog.CycleOK {
		t.Fatal(logs.events)
	}
}
func TestCycleRetryBackoffCapAndReset(t *testing.T) {
	now := time.Now()
	var r cycleRetry
	for _, want := range []time.Duration{30, 60, 120, 240, 300, 300, 300} {
		r.result(now, 30*time.Second, errors.New("offline"))
		if r.delay != want*time.Second || r.ready(now) || !r.ready(now.Add(r.delay)) {
			t.Fatal(r, want)
		}
		now = now.Add(r.delay)
	}
	r.result(now, 30*time.Second, nil)
	if r.delay != 0 || !r.ready(now) {
		t.Fatal("success did not reset", r)
	}
	for _, err := range []error{managed.ErrState, spool.ErrState, deltasync.ErrBlocked} {
		if !fatalCycleError(err) {
			t.Fatal("unsafe state retried", err)
		}
	}
}
func TestInstallerPreparesCompletePrivateLogSidecar(t *testing.T) {
	root := t.TempDir() + "/state"
	if got := runSetupLogs([]string{"--state", root}); got != 0 {
		t.Fatal(got)
	}
	logs, e := runlog.Open(runlog.Sidecar(root), runlog.Agent)
	if e != nil {
		t.Fatal(e)
	}
	if e = logs.Write(runlog.Starting); e != nil {
		t.Fatal(e)
	}
	if e = logs.Close(); e != nil {
		t.Fatal(e)
	}
	if got := runSetupLogs([]string{"--state", root}); got != 0 {
		t.Fatal("provision not idempotent", got)
	}
}
