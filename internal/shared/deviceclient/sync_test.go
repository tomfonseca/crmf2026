package deviceclient

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
)

func TestSyncHeartbeatRequiresAuthenticatedServerDeclaration(t *testing.T) {
	for _, capability := range []string{"", agentcontrol.HeartbeatSyncCapability, agentcontrol.HeartbeatSyncCapability + ",unknown", agentcontrol.HeartbeatSyncV5Capability} {
		t.Run(capability, func(t *testing.T) {
			config := observationFixture()
			posts := 0
			server, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(agentcontrol.ConfigCapabilitiesHeader) != agentcontrol.EffectivePolicyCapability+","+agentcontrol.DeltaSyncCapability {
					t.Error("changed legacy negotiation")
				}
				if r.Header.Get(agentcontrol.HeartbeatCapabilitiesHeader) != agentcontrol.HeartbeatSyncV5Capability {
					t.Error("missing separate v5 opt-in")
				}
				if r.Method == "POST" {
					posts++
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				if capability != "" {
					w.Header().Set(agentcontrol.ConfigCapabilitiesHeader, capability)
				}
				_ = json.NewEncoder(w).Encode(config)
			})
			c, e := NewDeltaOperational(Config{Origin: server.URL, RootCAs: roots}, config.Identity)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			schema := 4
			if capability == agentcontrol.HeartbeatSyncV5Capability {
				schema = 5
			}
			h := agentcontrol.Heartbeat{Schema: schema, AgentVersion: "dev", Arch: "386", Telemetry: &agentcontrol.Telemetry{Inventory: &machineinfo.Report{Schema: 1}, Sync: &agentcontrol.SyncTelemetry{IntervalSeconds: 30, Mode: "idle", Cycles: ""}}}
			if _, e = c.Heartbeat(t.Context(), "synthetic-token", h); e == nil {
				t.Fatal("unnegotiated v4")
			}
			if _, e = c.Configuration(t.Context(), "synthetic-token"); e != nil {
				t.Fatal(e)
			}
			_, e = c.Heartbeat(t.Context(), "synthetic-token", h)
			want := capability == agentcontrol.HeartbeatSyncCapability || capability == agentcontrol.HeartbeatSyncV5Capability
			if (e == nil) != want || (posts == 1) != want {
				t.Fatalf("cap=%q posts=%d err=%v", capability, posts, e)
			}
		})
	}
}
