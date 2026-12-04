package deviceclient

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/google/uuid"
)

func TestColdTransportAndReceiptsExact(t *testing.T) {
	generation, _ := uuid.NewV7()
	calls := 0
	bad := false
	server, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			if r.URL.Path != "/v1/batches/cold" || r.Header.Get("Idempotency-Key") == "" || !validColdHeader(r.Header.Get("X-CRMF-Announcement")) {
				t.Error("wrong cold request")
			}
			w.WriteHeader(202)
			_, _ = fmt.Fprintf(w, `{"day":"2026-04-01","generation":%q,"part":1,"state":"received"}`, generation.String())
		} else if bad {
			_, _ = fmt.Fprint(w, `{"state":"applied","reason":null}`)
		} else {
			_, _ = fmt.Fprint(w, `{"state":"applied"}`)
		}
	})
	defer server.Close()
	c, e := NewRaw(Config{Origin: server.URL, RootCAs: roots}, observationFixture().Identity)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	body := []byte("synthetic")
	sum := sha256.Sum256(body)
	a := batchmeta.Announcement{Version: 3, Stream: "sales_items", Track: "cold", Mode: "snapshot", WindowFrom: "2026-04-01", WindowTo: "2026-04-01", Generation: generation.String(), Part: 1, Parts: 1, ConnectorVersion: "synthetic", Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}
	if e = c.ColdPart(t.Context(), "synthetic", uuid.New(), a, body); e != nil {
		t.Fatal(e)
	}
	p, e := c.ColdStatus(t.Context(), "synthetic", a.WindowFrom, a.Generation)
	if e != nil || p.State != "applied" {
		t.Fatal(p, e)
	}
	bad = true
	if _, e = c.ColdStatus(t.Context(), "synthetic", a.WindowFrom, a.Generation); e == nil {
		t.Fatal("non-exact receipt accepted")
	}
	if _, e = c.ColdStatus(t.Context(), "synthetic", "../escape", a.Generation); e == nil || calls != 3 {
		t.Fatal("unsafe route sent")
	}
	data, _ := json.Marshal(a)
	if len(data) == 0 {
		t.Fatal("empty metadata")
	}
}
func TestColdCapabilityNegotiation(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   bool
	}{
		{"", false}, {agentcontrol.HistoryColdCapability, true}, {agentcontrol.HistoryColdCapability + "," + agentcontrol.HeartbeatSyncCapability, true}, {agentcontrol.HistoryColdCapability + ",unknown", false}, {agentcontrol.HistoryColdCapability + "," + agentcontrol.HistoryColdCapability, false},
	} {
		got := agentcontrol.ParseConfigCapabilities([]string{tc.header})
		if got.HistoryCold != tc.want {
			t.Fatal(tc, got)
		}
	}
}
