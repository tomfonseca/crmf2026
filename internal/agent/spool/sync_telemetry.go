package spool

import (
	"context"
	"encoding/json"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// SaveSyncTelemetry replaces a single bounded summary, not an unbounded event log.
// DataThrough is merged from receipt-confirmed state, never from the caller.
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
	cycles := ""
	if st.Telemetry != nil {
		cycles = st.Telemetry.Cycles
	}
	cycles += string(outcome)
	if len(cycles) > 40 {
		cycles = cycles[len(cycles)-40:]
	}
	summary.Cycles = cycles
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
	summary.DataThrough = st.DataThrough
	if !summary.Valid() {
		return nil, ErrState
	}
	return &summary, nil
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
