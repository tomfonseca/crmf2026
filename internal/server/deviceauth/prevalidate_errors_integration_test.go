//go:build integration && linux

package deviceauth_test

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/paircode"
)

func TestPrevalidateHTTPProblemsAndThirtySecondPlan(t *testing.T) {
	for _, state := range []string{"thirty-seconds", "unknown", "expired", "expired-plan", "revoked", "store", "plan", "rate"} {
		t.Run(state, func(t *testing.T) {
			f := setup(t)
			if state == "expired" || state == "expired-plan" {
				// Pairing timestamps are immutable: insert an already expired proof before
				// binding its pending enrollment, rather than editing a live proof.
				code, e := paircode.New()
				if e != nil {
					t.Fatal(e)
				}
				f.code = code
				hash := sha256.Sum256([]byte(code))
				f.exec(t, `INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at) SELECT $1,id,version,clock_timestamp()-interval '73 hours',clock_timestamp()-interval '1 hour' FROM core.stores WHERE id=$2`, hash[:], f.store)
			}
			reserveInstaller(t, f, 4)
			wantStatus, wantType := 200, ""
			code := f.code
			switch state {
			case "thirty-seconds":
				f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":30,"modules":["core","realtime"]}' WHERE tenant_id=$1`, f.tenant)
			case "unknown":
				code = "ABCD2345"
				wantStatus, wantType = 401, "installation_code_rejected"
			case "revoked":
				f.exec(t, `UPDATE core.pairing_codes SET revoked_at=clock_timestamp() WHERE store_id=$1`, f.store)
				wantStatus, wantType = 401, "installation_code_rejected"
			case "expired", "expired-plan":
				if state == "expired-plan" {
					f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":0}' WHERE tenant_id=$1`, f.tenant)
				}
				wantStatus, wantType = 401, "installation_code_rejected"
			case "store":
				f.exec(t, `UPDATE core.tenants SET status='suspended' WHERE id=$1`, f.tenant)
				wantStatus, wantType = 409, "installation_store_unavailable"
			case "plan":
				f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":0}' WHERE tenant_id=$1`, f.tenant)
				wantStatus, wantType = 503, "installation_plan_unavailable"
			case "rate":
				// The proof budget is shared with pairing, not a new unlimited oracle.
				for range 6 {
					_, _ = f.service.PrevalidateInstallation(f.ctx, f.ip, f.code)
				}
				wantStatus, wantType = 429, "installation_attempts_limited"
			}
			g, e := httpapi.NewDeviceInstallationHandler(f.service, nil)
			if e != nil {
				t.Fatal(e)
			}
			url, client := boundedDeviceTLS(t, g)
			// For rate use the same proof slot regardless of the TLS peer address.
			request, e := http.NewRequestWithContext(f.ctx, "POST", url+"/v1/devices/install/prevalidate", strings.NewReader(`{"code":"`+code+`"}`))
			if e != nil {
				t.Fatal(e)
			}
			request.Header.Set("Content-Type", "application/json")
			response, e := client.Do(request)
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = response.Body.Close() }()
			var body map[string]any
			if json.NewDecoder(response.Body).Decode(&body) != nil {
				t.Fatal("invalid JSON")
			}
			if response.StatusCode != wantStatus || response.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("wrong response: %d %+v", response.StatusCode, body)
			}
			if wantStatus == 200 {
				if body["hot_interval_seconds"] != float64(30) {
					t.Fatalf("wrong interval: %+v", body)
				}
			} else if body["type"] != wantType || len(body) != 3 {
				t.Fatalf("wrong/unsafe problem: %+v", body)
			}
		})
	}
}
