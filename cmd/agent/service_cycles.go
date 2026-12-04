package main

import (
	"context"
	"os"
	"strconv"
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
		reportFailure(logs, "heartbeat", heartbeatReason(e))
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

// scheduledAgentCycles owns both clocks in the same goroutine as all work.
// Policy changes reset only the queue ticker, never the active operation or an
// unchanged ticker (which would postpone every tick after a config read).
func scheduledAgentCycles(ctx context.Context, ops interface {
	serviceOperations
	QueueInterval() time.Duration
}, h agentcontrol.Heartbeat, logs eventLog, initial agentcontrol.Config) error {
	if cold, ok := ops.(interface {
		RunCold(context.Context, time.Duration, func(string))
	}); ok {
		coldCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		pause := 30 * time.Second
		if seconds, e := strconv.Atoi(os.Getenv("CRMF_HISTORY_PAUSE_SECONDS")); e == nil && seconds >= 1 && seconds <= 3600 {
			pause = time.Duration(seconds) * time.Second
		}
		go func() {
			defer close(done)
			cold.RunCold(coldCtx, pause, func(reason string) {
				stage, detail := coldFailure(reason)
				reportFailure(logs, stage, detail)
				event := runlog.ColdReadSendFailed
				if stage == "cold_send" {
					reason = "send"
				}
				switch reason {
				case "day_still_hot":
					event = runlog.ColdDayHot
				case "checksum_mismatch":
					event = runlog.ColdChecksumMismatch
				case "state":
					event = runlog.ColdStateFailed
				case "spool":
					event = runlog.ColdSpoolFailed
				case "read":
					event = runlog.ColdReadFailed
				case "send":
					event = runlog.ColdSendFailed
				}
				_ = logs.Write(event)
			})
		}()
		defer func() { stop(); <-done }()
	}
	beats := time.NewTicker(time.Duration(initial.HeartbeatInterval) * time.Second)
	defer beats.Stop()
	interval := ops.QueueInterval()
	queues := time.NewTicker(interval)
	defer queues.Stop()
	updateQueue := func() {
		if next := ops.QueueInterval(); next != interval {
			interval = next
			queues.Reset(interval)
		}
	}
	return agentCycles(ctx, ops, h, logs, beats.C, queues.C, func(c agentcontrol.Config) {
		beats.Reset(time.Duration(c.HeartbeatInterval) * time.Second)
		updateQueue()
	}, updateQueue)
}

// Starts only after the initial acknowledged heartbeat/readiness, with an
// immediate prepared queue pass. Beat has priority if both timers are pending.
// Long bounded raw I/O can delay presence: its cadence is not a hard realtime SLA.
// Transient failures wait for another tick; unsafe local state still stops.
func agentCycles(ctx context.Context, ops serviceOperations, h agentcontrol.Heartbeat, logs eventLog, beats, queues <-chan time.Time, afterBeat func(agentcontrol.Config), afterQueue func()) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	var queueRetry, beatRetry cycleRetry
	runQueue := func() error {
		if !queueRetry.ready(time.Now()) {
			return nil
		}
		e := preparedCycle(ctx, ops, logs)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if fatalCycleError(e) {
			return cycleStageError{"ciclo", e}
		}
		queueRetry.result(time.Now(), queueInterval(ops), e)

		if afterQueue != nil {
			afterQueue()
		}
		return nil
	}
	runBeat := func() error {
		if !beatRetry.ready(time.Now()) {
			return nil
		}
		c, e := presenceCycleResult(ctx, ops, h, logs)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if fatalCycleError(e) {
			return cycleStageError{"heartbeat", e}
		}
		beatRetry.result(time.Now(), queueInterval(ops), e)
		if e != nil {
			return nil
		}
		if afterBeat != nil {
			afterBeat(c)
		}
		return nil
	}
	if e := runQueue(); e != nil {
		return e
	}
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		select {
		case <-beats:
			if e := runBeat(); e != nil {
				return e
			}
			continue
		default:
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-beats:
			if e := runBeat(); e != nil {
				return e
			}
		case <-queues:
			if e := runQueue(); e != nil {
				return e
			}
		}
	}
}
