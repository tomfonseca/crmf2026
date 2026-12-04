package main

import (
	"context"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"testing"
	"time"
)

type coldCycleOps struct {
	cycleOps
	coldDone chan struct{}
	pause    chan time.Duration
}

func (o *coldCycleOps) QueueInterval() time.Duration { return 5 * time.Millisecond }
func (o *coldCycleOps) RunCold(ctx context.Context, pause time.Duration, report func(string)) {
	defer close(o.coldDone)
	o.pause <- pause
	report("send")
	<-ctx.Done()
}
func TestColdSendFailureNeverFailsOrBlocksHotServiceCycle(t *testing.T) {
	t.Setenv("CRMF_HISTORY_PAUSE_SECONDS", "17")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	o := &coldCycleOps{cycleOps: cycleOps{calls: make(chan string, 16)}, coldDone: make(chan struct{}), pause: make(chan time.Duration, 1)}
	logs := &cycleLog{}
	done := make(chan error, 1)
	go func() {
		done <- scheduledAgentCycles(ctx, o, agentcontrol.Heartbeat{}, logs, agentcontrol.Config{HeartbeatInterval: 60})
	}()
	for i := 0; i < 3; i++ {
		select {
		case <-o.calls:
		case <-time.After(time.Second):
			t.Fatal("hot waited for failed cold sender")
		}
	}
	if pause := <-o.pause; pause != 17*time.Second {
		t.Fatal("pause not configured", pause)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("service did not stop")
	}
	select {
	case <-o.coldDone:
	default:
		t.Fatal("service released state before cold stopped")
	}
	logs.mu.Lock()
	defer logs.mu.Unlock()
	coldFailed, hotFailed := false, false
	for _, event := range logs.events {
		coldFailed = coldFailed || event == runlog.ColdSendFailed
		hotFailed = hotFailed || event == runlog.CycleFailed
	}
	if !coldFailed || hotFailed {
		t.Fatal("cold polluted hot telemetry", logs.events)
	}
}
