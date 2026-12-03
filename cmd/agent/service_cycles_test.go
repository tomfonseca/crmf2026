package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

type cycleOps struct {
	calls chan string
	fail  string
	block bool
}

func (o *cycleOps) call(ctx context.Context, name string) error {
	o.calls <- name
	if o.block {
		<-ctx.Done()
		return ctx.Err()
	}
	if o.fail == name {
		return errors.New("synthetic unavailable")
	}
	return nil
}
func (o *cycleOps) Observe(ctx context.Context, _ agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	return agentcontrol.Config{}, o.call(ctx, "beat")
}
func (o *cycleOps) QueueOnce(ctx context.Context) error { return o.call(ctx, "queue") }

type cycleLog struct {
	mu     sync.Mutex
	events []runlog.Event
	fail   runlog.Event
}

func (l *cycleLog) Write(e runlog.Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
	if e == l.fail {
		return errors.New("synthetic log unavailable")
	}
	return nil
}
func TestServiceDualCadencePrioritizesPresenceAndStopsQuiescent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ops := &cycleOps{calls: make(chan string, 8)}
	logs := &cycleLog{}
	beats, queues := make(chan time.Time, 1), make(chan time.Time, 1)
	beats <- time.Time{}
	queues <- time.Time{}
	done := make(chan error, 1)
	go func() { done <- agentCycles(ctx, ops, agentcontrol.Heartbeat{}, logs, beats, queues, nil) }()
	for _, want := range []string{"queue", "beat", "queue"} {
		select {
		case got := <-ops.calls:
			if got != want {
				t.Fatalf("order %s wanted %s", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("cycle timeout")
		}
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not quiescent")
	}
}
func TestServiceCyclesNoHeartbeatReplayOrLogBypass(t *testing.T) {
	for _, mode := range []string{"write-lost", "log-failed", "queue-failed"} {
		t.Run(mode, func(t *testing.T) {
			ops := &cycleOps{calls: make(chan string, 8)}
			logs := &cycleLog{}
			if mode == "write-lost" {
				ops.fail = "beat"
			}
			if mode == "queue-failed" {
				ops.fail = "queue"
			}
			if mode == "log-failed" {
				logs.fail = runlog.HeartbeatStarted
			}
			beats := make(chan time.Time, 2)
			beats <- time.Time{}
			beats <- time.Time{}
			if e := agentCycles(context.Background(), ops, agentcontrol.Heartbeat{}, logs, beats, make(chan time.Time), nil); e == nil {
				t.Fatal("unconfirmed work accepted")
			}
			close(ops.calls)
			counts := map[string]int{}
			for call := range ops.calls {
				counts[call]++
			}
			wantBeat := 0
			if mode == "write-lost" {
				wantBeat = 1
			}
			if counts["beat"] != wantBeat || counts["queue"] != 1 {
				t.Fatal("replay or log bypass", counts)
			}
		})
	}
}
func TestServiceStopCancelsActiveCycleBeforeReturn(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ops := &cycleOps{calls: make(chan string, 8), block: true}
	done := make(chan error, 1)
	go func() {
		done <- agentCycles(ctx, ops, agentcontrol.Heartbeat{}, &cycleLog{}, make(chan time.Time), make(chan time.Time), nil)
	}()
	<-ops.calls
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("active work not canceled")
	}
}
