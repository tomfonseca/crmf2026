package deviceclient

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestOperationalUpdatedAgentDeclaresCapabilityAndAcceptsBothServers(t *testing.T) {
	for _, extended := range []bool{false, true} {
		config := observationFixture()
		if extended {
			from, realtime := "2026-05-01", false
			config.HistoryFrom, config.Realtime = &from, &realtime
			config.Version = config.Digest()
		}
		server, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values(agentcontrol.ConfigCapabilitiesHeader)) != 1 || r.Header.Get(agentcontrol.ConfigCapabilitiesHeader) != agentcontrol.EffectivePolicyCapability {
				t.Error("updated agent did not explicitly declare capability")
			}
			// Old centrals ignore the new header and still return legacy config.
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(config)
		})
		client, e := NewOperational(Config{Origin: server.URL, RootCAs: roots}, config.Identity)
		if e != nil {
			t.Fatal(e)
		}
		for _, heartbeat := range []bool{false, true} {
			var got agentcontrol.Config
			if heartbeat {
				got, e = client.Heartbeat(context.Background(), "synthetic-memory-token", agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "amd64"})
			} else {
				got, e = client.Configuration(context.Background(), "synthetic-memory-token")
			}
			if e != nil || !got.Valid() || got.Version != config.Version || (got.HistoryFrom != nil) != extended || (got.Realtime != nil) != extended {
				t.Fatalf("extended=%v heartbeat=%v: incompatible response: %v", extended, heartbeat, e)
			}
		}
		client.Close()
		server.Close()
	}
}
