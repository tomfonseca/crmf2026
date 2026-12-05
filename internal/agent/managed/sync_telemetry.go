package managed

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/agent/inventory"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

// Caller holds the installation mutex. Negotiation is live and memory-only.
func (s *Store) sampleHeartbeat(ctx context.Context, h *agentcontrol.Heartbeat, supported bool, interval time.Duration, v5 ...bool) {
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
	if len(v5) > 0 && v5[0] {
		h.Schema = 5
		if cold, e := spool.ObserveSyncTelemetry(ctx, s.root+".history", s.config.Source.SourceStore); e == nil && cold != nil {
			summary.HistoryDays = cold.HistoryDays
			summary.Failures = append(append([]agentcontrol.SyncFailure(nil), summary.Failures...), cold.Failures...)
			sort.SliceStable(summary.Failures, func(i, j int) bool { return summary.Failures[i].At > summary.Failures[j].At })
		}
		summary.BoundDetails()
	} else {
		summary = agentcontrol.LegacySync(summary)
	}
	h.Telemetry.Sync = &summary
	agentcontrol.BoundHeartbeat(h)
}
