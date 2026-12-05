package spool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// SaveSyncTelemetry replaces a single bounded summary, not an unbounded event log.
// A read freshness candidate is committed with the cycle result, never with an
// individual receipt. A completed delta can advance it during hourly repair.
func (s *Store) SaveSyncTelemetry(ctx context.Context, summary agentcontrol.SyncTelemetry, outcome byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.schema < 5 || !summary.Valid() || (outcome != 'a' && outcome != 'p' && outcome != 'r' && outcome != 'f') {
		return ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	pending, e := s.syncNeedsRecovery(ctx)
	if e != nil {
		return e
	}
	if outcome != 'f' && !pending && summary.DataThrough != "" {
		next, e := time.Parse(time.RFC3339, summary.DataThrough)
		if e != nil {
			return ErrState
		}
		// The candidate must be the successful read observation, not end/send time.
		readAt, readErr := time.Parse(time.RFC3339, summary.ERPLastReadAt)
		if readErr != nil || next.After(readAt) {
			return ErrState
		}
		previous, _ := time.Parse(time.RFC3339, st.ReadThrough)
		if next.After(previous) {
			st.ReadThrough = summary.DataThrough
		}
	}
	cycles := ""
	if st.Telemetry != nil {
		cycles = st.Telemetry.Cycles
	}
	cycles += string(outcome)
	if len(cycles) > 40 {
		cycles = cycles[len(cycles)-40:]
	}
	// The current writer owns scalars; carry durable detail from the previous cycle.
	if st.Telemetry != nil {
		summary.Failures = st.Telemetry.Failures
		summary.CycleLog = st.Telemetry.CycleLog
	}
	if summary.LastCycleAt != "" && summary.LastCycleMS != nil {
		// Legacy cycles lack timing; start the detailed window at the first known sample.
		if len(summary.CycleLog) == 0 {
			cycles = string(outcome)
		}
		summary.CycleLog = append(summary.CycleLog, agentcontrol.SyncCycle{At: summary.LastCycleAt, MS: *summary.LastCycleMS, Result: string(outcome)})
		if len(summary.CycleLog) > 40 {
			summary.CycleLog = summary.CycleLog[len(summary.CycleLog)-40:]
		}
	}
	summary.Cycles = cycles
	summary.BoundDetails()
	summary.DataThrough = ""
	st.Telemetry = &summary
	b, e := json.Marshal(st)
	if e != nil {
		return ErrState
	}
	_, e = s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(b))
	return e
}

func (s *Store) SyncTelemetry(ctx context.Context) (*agentcontrol.SyncTelemetry, error) {
	st, e := s.SyncState(ctx)
	if e != nil || st.Telemetry == nil {
		return nil, e
	}
	summary := *st.Telemetry
	summary.DataThrough = st.ReadThrough
	if !summary.Valid() {
		return nil, ErrState
	}
	return &summary, nil
}

// SyncNeedsRecovery reports staged intents whose receipt/checkpoint is unfinished.
func (s *Store) SyncNeedsRecovery(ctx context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 5 {
		return false, ErrState
	}
	return s.syncNeedsRecovery(ctx)
}
func (s *Store) syncNeedsRecovery(ctx context.Context) (bool, error) {
	var pending bool
	e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_intents WHERE applied=0)").Scan(&pending)
	return pending, e
}

// ObserveSyncTelemetry uses the same existing-spool, read-only lease as usage.
func ObserveSyncTelemetry(ctx context.Context, root string, store int32) (summary *agentcontrol.SyncTelemetry, err error) {
	s, e := open(ctx, root, store, false, true)
	if e != nil {
		return nil, e
	}
	defer func() {
		if s.Close() != nil {
			summary = nil
			err = ErrState
		}
	}()
	return s.SyncTelemetry(ctx)
}
