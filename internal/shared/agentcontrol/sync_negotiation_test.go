package agentcontrol

import "testing"

func TestHeartbeatV5OptInPreservesInstalledStrictParsers(t *testing.T) {
	for _, values := range [][]string{nil, {""}, {HeartbeatSyncCapability}, {HeartbeatSyncV5Capability + ",unknown"}, {HeartbeatSyncV5Capability, HeartbeatSyncV5Capability}} {
		if got := HeartbeatResponseCapabilities(values); got != HeartbeatSyncCapability {
			t.Fatalf("legacy received unknown token: %q", got)
		}
	}
	got := HeartbeatResponseCapabilities([]string{HeartbeatSyncV5Capability})
	c := ParseConfigCapabilities([]string{got + "," + HistoryColdCapability})
	if !c.HeartbeatSync || !c.HeartbeatSyncV5 || !c.HistoryCold {
		t.Fatal("new negotiation failed", c)
	}
}
