package agentcontrol

import (
	"encoding/json"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"testing"
)

func TestInventoryRequiresExplicitHeartbeatV3(t *testing.T) {
	h := Heartbeat{Schema: 3, AgentVersion: "0.1.0", Arch: "amd64", Telemetry: &Telemetry{Inventory: &machineinfo.Report{Schema: 1}}}
	b, _ := json.Marshal(h)
	decoded, e := DecodeHeartbeat(b)
	if e != nil || decoded.Telemetry.Inventory == nil {
		t.Fatal("inventory lost")
	}
	h.Schema = 2
	b, _ = json.Marshal(h)
	if _, e := DecodeHeartbeat(b); e == nil {
		t.Fatal("inventory silently changed V2 contract")
	}
	h.Schema = 3
	h.Telemetry.Inventory = nil
	b, _ = json.Marshal(h)
	if _, e := DecodeHeartbeat(b); e == nil {
		t.Fatal("V3 missing inventory accepted")
	}
}
