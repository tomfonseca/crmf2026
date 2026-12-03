package deviceclient

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestPrevalidationUsesRestrictedTLSWithoutEnrollment(t *testing.T) {
	for _, protocol := range []string{"1", "", "2"} {
		t.Run("protocol_"+protocol, func(t *testing.T) {
			var requests atomic.Int32
			now := time.Now().UTC()
			d := installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, NetworkName: "Synthetic network", StoreName: "Synthetic store", DeviceName: "Synthetic installer", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != "POST" || r.URL.Path != "/v1/devices/install/prevalidate" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("prevalidation escaped its route or carried credentials")
				}
				var in struct {
					Code string `json:"code"`
				}
				if json.NewDecoder(r.Body).Decode(&in) != nil || in.Code != "ABCD2345" {
					t.Error("invalid synthetic request")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				if protocol != "" {
					w.Header().Set("X-CRMF-Installer-Protocol", protocol)
				}
				_ = json.NewEncoder(w).Encode(d)
			}))
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			client, e := New(Config{Origin: server.URL, RootCAs: roots})
			if e != nil {
				t.Fatal(e)
			}
			defer client.Close()
			result, e := client.PrevalidateInstallation(context.Background(), "ABCD2345")
			if protocol == "1" {
				if e != nil || result != d {
					t.Fatal("valid prevalidation failed", e)
				}
			} else if e == nil {
				t.Fatal("unversioned prevalidation accepted")
			}
			if requests.Load() != 1 {
				t.Fatal("prevalidation retried")
			}
		})
	}
}
