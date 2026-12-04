package managed

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/inventory"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// Caller holds the installation mutex. Negotiation is live and memory-only.
func (s *Store) sampleHeartbeat(ctx context.Context, h *agentcontrol.Heartbeat, supported bool, interval time.Duration) {
	h.Telemetry = s.sampleTelemetry(ctx)
	if h.Schema < 3 {
		return
	}
	h.Schema = 3
	report := inventory.Collect()
	h.Telemetry.Inventory = &report
	if !supported {
		return
	}
	summary := agentcontrol.SyncTelemetry{IntervalSeconds: int(interval / time.Second), Mode: "idle"}
	if saved, e := spool.ObserveSyncTelemetry(ctx, filepath.Join(s.root, "spool"), s.config.Source.SourceStore); e != nil {
		summary.Mode = "blocked"
	} else if saved != nil {
		summary = *saved
	}
	summary.IntervalSeconds = int(interval / time.Second)
	summary.History = s.historySummary
	if s.historyInitial && summary.Mode != "blocked" {
		summary.Mode = "initial"
	}
	if s.syncBlocked != "" {
		summary.Mode = "blocked"
	}
	volume := strings.ToUpper(filepath.VolumeName(filepath.Join(s.root, "spool")))
	summary.SpoolVolume = ""
	for _, v := range report.Volumes {
		if v.Unit == volume {
			summary.SpoolVolume = volume
			break
		}
	}
	h.Schema = 4
	h.Telemetry.Sync = &summary
	agentcontrol.BoundHeartbeat(h)
}
