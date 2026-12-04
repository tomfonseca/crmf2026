package main

import (
	"errors"
	"time"

	"github.com/crmf/crmf/internal/agent/deltasync"
	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/runlog"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

type cycleStageError struct {
	stage string
	cause error
}

func (e cycleStageError) Error() string { return "agent cycle requires inspection: " + e.stage }
func (e cycleStageError) Unwrap() error { return e.cause }

func fatalCycleError(e error) bool {
	return errors.Is(e, deviceclient.ErrOperationalIdentity) || errors.Is(e, runlog.ErrLog) || errors.Is(e, deltasync.ErrPlan) || errors.Is(e, managed.ErrState) || errors.Is(e, spool.ErrState) ||
		errors.Is(e, spool.ErrPrivate) || errors.Is(e, deltasync.ErrBlocked) ||
		errors.Is(e, transfer.ErrUnconfirmed) || errors.Is(e, deviceclient.ErrInlineRejected)
}
func queueInterval(ops serviceOperations) time.Duration {
	if p, ok := ops.(interface{ QueueInterval() time.Duration }); ok {
		return p.QueueInterval()
	}
	return 30 * time.Second
}

type cycleRetry struct {
	delay time.Duration
	next  time.Time
}

func (r *cycleRetry) ready(now time.Time) bool { return !now.Before(r.next) }
func (r *cycleRetry) result(now time.Time, interval time.Duration, err error) {
	if err == nil {
		*r = cycleRetry{}
		return
	}
	if r.delay == 0 {
		r.delay = interval
	} else {
		r.delay *= 2
	}
	r.delay = min(max(r.delay, interval), 5*time.Minute)
	r.next = now.Add(r.delay)
}
