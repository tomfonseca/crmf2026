//go:build windows

package managed

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestHeartbeatSyncNegotiatedOnEveryObservation(t *testing.T) {
	_, session, peer := sessionFixture(t)
	// This is the v3 entry point used by a device-bound installation. Each Observe
	// resamples/upgrades a copy; losing support must downgrade the next POST.
	session.owner.mu.Lock()
	session.owner.config.ExpectedDeviceID = &peer.identity.DeviceID
	session.owner.mu.Unlock()
	input := session.owner.HeartbeatMessage("dev", "amd64")
	for _, tc := range []struct {
		cap    string
		schema int
	}{
		{"", 3}, {agentcontrol.HeartbeatSyncCapability, 4}, {agentcontrol.HeartbeatSyncV5Capability, 5}, {agentcontrol.HeartbeatSyncCapability + "," + agentcontrol.HeartbeatSyncV5Capability, 5}, {"", 3},
		{agentcontrol.HeartbeatSyncCapability + ",unknown", 3},
		{agentcontrol.HeartbeatSyncCapability + "," + agentcontrol.HeartbeatSyncCapability, 3},
		{agentcontrol.HeartbeatSyncCapability, 4},
	} {
		peer.mu.Lock()
		peer.heartbeatCapabilities = tc.cap
		peer.mu.Unlock()
		if _, e := session.Observe(t.Context(), input); e != nil {
			t.Fatal(tc, e)
		}
		peer.mu.Lock()
		got := peer.lastHeartbeat
		peer.mu.Unlock()
		if got.Schema != tc.schema {
			t.Fatalf("cap %q schema %d", tc.cap, got.Schema)
		}
		if tc.schema >= 4 {
			s := got.Telemetry.Sync
			if s == nil || s.IntervalSeconds < 1 || s.Cycles != "" || s.History != nil || s.DataThrough != "" || s.ERPLastReadAt != "" || s.LastCycleAt != "" || s.Mode != "idle" {
				t.Fatalf("invented unknowns %+v", s)
			}
			raw, _ := json.Marshal(got)
			if len(raw) > agentcontrol.HeartbeatLimit(tc.schema) {
				t.Fatal("oversized heartbeat")
			}
		} else if got.Telemetry.Sync != nil {
			t.Fatal("sync leaked to v3")
		}
	}
	if input.Schema != 3 || input.Telemetry.Sync != nil {
		t.Fatal("mutated periodic template")
	}
}
