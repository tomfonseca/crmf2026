//go:build windows

package managed

import (
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"os"
	"testing"
)

func TestColdCapabilityAbsenceDoesNotCreateSpoolOrReadERP(t *testing.T) {
	_, session, _ := sessionFixture(t)
	if reason := session.coldStep(t.Context()); reason != "" {
		t.Fatal(reason)
	}
	if _, e := os.Lstat(session.owner.root + ".history"); !os.IsNotExist(e) {
		t.Fatal("cold ran without negotiated capability", e)
	}
}
func TestHeartbeatReportsInitialHistoryWithoutChangingHotCycles(t *testing.T) {
	_, session, peer := sessionFixture(t)
	session.owner.mu.Lock()
	session.owner.config.ExpectedDeviceID = &peer.identity.DeviceID
	session.owner.historySummary = &agentcontrol.SyncHistory{MonthsTarget: 12, MonthsDone: 3, Percent: 27}
	session.owner.historyInitial = true
	session.owner.mu.Unlock()
	peer.mu.Lock()
	peer.heartbeatCapabilities = agentcontrol.HeartbeatSyncCapability
	peer.mu.Unlock()
	if _, e := session.Observe(t.Context(), session.owner.HeartbeatMessage("dev", "amd64")); e != nil {
		t.Fatal(e)
	}
	peer.mu.Lock()
	got := peer.lastHeartbeat
	peer.mu.Unlock()
	if got.Schema != 4 || got.Telemetry.Sync.Mode != "initial" || got.Telemetry.Sync.History == nil || got.Telemetry.Sync.History.Percent != 27 || got.Telemetry.Sync.Cycles != "" {
		t.Fatal("history corrupted hot telemetry", got)
	}
}
