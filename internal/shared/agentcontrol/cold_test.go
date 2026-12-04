package agentcontrol

import "testing"

func TestColdCapabilityPreservesHeartbeatNegotiation(t *testing.T) {
	c := ParseConfigCapabilities([]string{HeartbeatSyncCapability + "," + HistoryColdCapability})
	if !c.HeartbeatSync || !c.HistoryCold {
		t.Fatal(c)
	}
	if got := ParseConfigCapabilities([]string{HistoryColdCapability + "," + HistoryColdCapability}); got != (ConfigCapabilities{}) {
		t.Fatal("duplicate cold capability accepted")
	}
}
