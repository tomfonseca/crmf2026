package spool

import (
	"context"
	"encoding/json"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// Sidecar and hot writers use the same bounded metadata storage. No ERP access.
func (s *Store) updateSyncDetails(ctx context.Context, update func(*agentcontrol.SyncTelemetry)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.uncertain || s.schema < 5 {
		return ErrState
	}
	st, e := s.syncState(ctx)
	if e != nil {
		return e
	}
	if st.Telemetry == nil {
		st.Telemetry = &agentcontrol.SyncTelemetry{IntervalSeconds: 30, Mode: "idle"}
	}
	update(st.Telemetry)
	st.Telemetry.BoundDetails()
	if !st.Telemetry.Valid() {
		return ErrState
	}
	b, e := json.Marshal(st)
	if e != nil {
		return ErrState
	}
	_, e = s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(b))
	return e
}
func (s *Store) RecordSyncFailure(ctx context.Context, f agentcontrol.SyncFailure) error {
	return s.updateSyncDetails(ctx, func(t *agentcontrol.SyncTelemetry) { t.Failures = append([]agentcontrol.SyncFailure{f}, t.Failures...) })
}
func (s *Store) RecordHistoryDay(ctx context.Context, d agentcontrol.SyncDay) error {
	return s.updateSyncDetails(ctx, func(t *agentcontrol.SyncTelemetry) {
		days := []agentcontrol.SyncDay{d}
		for _, old := range t.HistoryDays {
			if old.Day != d.Day {
				days = append(days, old)
			}
		}
		t.HistoryDays = days
	})
}
