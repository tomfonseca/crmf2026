package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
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
		return managed.ErrState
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
		return runlog.ErrLog
	}
	return nil
}

type gatedCycleOps struct {
	entered chan string
	release chan struct{}
}

func (o *gatedCycleOps) call(ctx context.Context, name string) error {
	o.entered <- name
	select {
	case <-o.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (o *gatedCycleOps) Observe(ctx context.Context, _ agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	seconds := 10
	return agentcontrol.Config{HotInterval: &seconds, HeartbeatInterval: 60}, o.call(ctx, "beat")
}
func (o *gatedCycleOps) QueueOnce(ctx context.Context) error { return o.call(ctx, "queue") }

func TestServiceIntervalChangeNeverInterruptsOrOverlapsActiveCycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ops := &gatedCycleOps{entered: make(chan string, 8), release: make(chan struct{})}
	beats, queues := make(chan time.Time, 1), make(chan time.Time, 1)
	changed := make(chan agentcontrol.Config, 1)
	done := make(chan error, 1)
	go func() {
		done <- agentCycles(ctx, ops, agentcontrol.Heartbeat{}, &cycleLog{}, beats, queues, func(c agentcontrol.Config) { changed <- c }, nil)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("active cycle did not quiesce")
		}
	}()
	for i, want := range []string{"queue", "beat", "queue"} {
		select {
		case got := <-ops.entered:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("lost pending cycle")
		}
		if i == 0 {
			beats <- time.Time{}
			queues <- time.Time{}
		}
		select {
		case extra := <-ops.entered:
			t.Fatal("overlapping operation", extra)
		case <-time.After(30 * time.Millisecond):
		}
		if i == 2 {
			break
		} // cancellation must also quiesce this active tick
		ops.release <- struct{}{}
	}
	select {
	case c := <-changed:
		if c.HotInterval == nil || *c.HotInterval != 10 || c.HeartbeatInterval != 60 {
			t.Fatal("policy not passed to clock owner", c)
		}
	default:
		t.Fatal("confirmed policy not applied before next queue")
	}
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
	go func() { done <- agentCycles(ctx, ops, agentcontrol.Heartbeat{}, logs, beats, queues, nil, nil) }()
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
			if e := agentCycles(context.Background(), ops, agentcontrol.Heartbeat{}, logs, beats, make(chan time.Time), nil, nil); e == nil {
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
		done <- agentCycles(ctx, ops, agentcontrol.Heartbeat{}, &cycleLog{}, make(chan time.Time), make(chan time.Time), nil, nil)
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
