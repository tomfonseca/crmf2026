package managed

import (
	"context"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

// Best effort for failure before Runner owns telemetry. Never queries ERP or
// repairs a missing/untrusted spool merely to report a failure.
func (s *Store) recordCycleFailure(ctx context.Context, started time.Time, interval time.Duration, cause error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return
	}
	local, e := spool.Open(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore)
	if e != nil {
		return
	}
	defer func() {
		if local.Close() != nil {
			quarantined.Store(local, true)
			s.uncertain = true
		}
	}()
	if local.EnableSync(ctx, spool.TransferTarget{Origin: s.config.Origin, Identity: state.Identity}) != nil {
		return
	}
	summary := agentcontrol.SyncTelemetry{IntervalSeconds: int(interval / time.Second), Mode: "blocked"}
	if previous, e := local.SyncTelemetry(ctx); e == nil && previous != nil {
		summary = *previous
	}
	ended := time.Now()
	ms := max(int64(0), ended.Sub(started).Milliseconds())
	summary.Mode = "blocked"
	summary.LastCycleAt = ended.UTC().Format(time.RFC3339)
	summary.LastCycleMS = &ms
	summary.NextCycleAt = ended.Add(interval).UTC().Format(time.RFC3339)
	_ = local.SaveSyncTelemetry(ctx, summary, 'f')
	_ = local.RecordSyncFailure(ctx, agentcontrol.SyncFailure{At: summary.LastCycleAt, Track: "hot", Stage: "ciclo", Reason: deviceclient.FailureReason(cause)})
}
