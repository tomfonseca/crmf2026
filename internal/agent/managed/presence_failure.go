package managed

import (
	"context"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"path/filepath"
	"time"
)

// Caller holds the installation mutex. Never create/repair state for telemetry.
func (s *Store) recordPresenceFailure(ctx context.Context, err error) {
	s.recordOperationalFailure(ctx, "hot", "heartbeat", deviceclient.FailureReason(err))
}
func (s *Store) recordOperationalFailure(ctx context.Context, track, stage, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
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
	_ = local.RecordSyncFailure(ctx, agentcontrol.SyncFailure{At: time.Now().UTC().Format(time.RFC3339), Track: track, Stage: stage, Reason: reason})
}
