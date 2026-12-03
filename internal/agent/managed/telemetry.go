package managed

import (
	"context"
	"path/filepath"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// Caller holds Store.mu with live original state already validated. No source
// query, executable/version scanning, secret field or raw error leaves here.
func (s *Store) sampleTelemetry(ctx context.Context) *agentcontrol.Telemetry {
	t := platformTelemetry(s.root)
	if usage, e := spool.ObserveUsage(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore); e == nil {
		t.Spool = &usage
	}
	return &t
}
