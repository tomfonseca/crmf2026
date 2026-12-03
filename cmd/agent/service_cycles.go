package main

import (
	"context"
	"time"

	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// One owner serializes presence and prepared transfers through one memory token.
// An explicitly armed one-day cycle may capture on a queue tick. Otherwise
// ticks send prepared lots only; neither mode selects ERP business dates.
type serviceOperations interface {
	Observe(context.Context, agentcontrol.Heartbeat) (agentcontrol.Config, error)
	QueueOnce(context.Context) error
}
type eventLog interface{ Write(runlog.Event) error }

func presenceCycle(ctx context.Context, ops serviceOperations, h agentcontrol.Heartbeat, logs eventLog) error {
	_, e := presenceCycleResult(ctx, ops, h, logs)
	return e
}
func presenceCycleResult(ctx context.Context, ops serviceOperations, h agentcontrol.Heartbeat, logs eventLog) (agentcontrol.Config, error) {
	if e := logs.Write(runlog.HeartbeatStarted); e != nil {
		return agentcontrol.Config{}, e
	}
	step, cancel := context.WithTimeout(ctx, 25*time.Second)
	confirmed, e := ops.Observe(step, h)
	cancel()
	event := runlog.HeartbeatOK
	if e != nil {
		event = runlog.HeartbeatFailed
	}
	if le := logs.Write(event); le != nil {
		return agentcontrol.Config{}, le
	}
	return confirmed, e
}
func preparedCycle(ctx context.Context, ops serviceOperations, logs eventLog) error {
	if e := logs.Write(runlog.CycleStarted); e != nil {
		return e
	}
	step, cancel := context.WithTimeout(ctx, 90*time.Second)
	e := ops.QueueOnce(step)
	cancel()
	event := runlog.CycleOK
	if e != nil {
		event = runlog.CycleFailed
		if ctx.Err() != nil {
			event = runlog.CycleCanceled
		}
	}
	if le := logs.Write(event); le != nil {
		return le
	}
	return e
}

// Starts only after the initial acknowledged heartbeat/readiness, with an
// immediate prepared queue pass. Beat has priority if both timers are pending.
// Long bounded raw I/O can delay presence: 60s cadence is not a hard realtime SLA.
// Every unconfirmed cycle stops, preserving old fail-closed queue semantics.
func agentCycles(ctx context.Context, ops serviceOperations, h agentcontrol.Heartbeat, logs eventLog, beats, queues <-chan time.Time, afterBeat func()) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := preparedCycle(ctx, ops, logs); e != nil {
		return e
	}
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		select {
		case <-beats:
			if e := presenceCycle(ctx, ops, h, logs); e != nil {
				return e
			}
			if afterBeat != nil {
				afterBeat()
			}
			continue
		default:
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-beats:
			if e := presenceCycle(ctx, ops, h, logs); e != nil {
				return e
			}
			if afterBeat != nil {
				afterBeat()
			}
		case <-queues:
			if e := preparedCycle(ctx, ops, logs); e != nil {
				return e
			}
		}
	}
}
