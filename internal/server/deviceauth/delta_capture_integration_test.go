//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/testlegacyconfig"
)

func TestDeltaCaptureRequiresOriginalSourceBinding(t *testing.T) {
	t.Setenv("CRMF_DELTA_SYNC_ENABLED", "1")
	for _, enrolled := range []bool{false, true} {
		f := setup(t)
		if enrolled {
			// The binding is immutable after enrollment: construct a genuinely
			// unbound legacy reservation rather than mutating its source_store.
			reserveInstaller(t, f, nil)
		}
		p := f.pair(t)
		access := f.access(t, p)
		f.exec(t, `UPDATE core.tenants SET schema_version=4 WHERE id=$1`, f.tenant)
		c, e := f.service.ConfigurationWithCapabilities(f.ctx, access.Token, agentcontrol.ConfigCapabilities{DeltaSync: true})
		if e != nil || !c.Valid() || c.CaptureAuthorized {
			t.Fatal("unbound source authorized", e)
		}
	}
}

func TestDeltaCaptureNegotiationAndLiveGates(t *testing.T) {
	f := setup(t)
	reserveInstaller(t, f, 4)
	p := f.pair(t)
	access := f.access(t, p)
	ingress, e := httpapi.NewDeviceOperationalHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, client := boundedDeviceTLS(t, ingress)
	for _, tt := range []struct {
		name, flag           string
		headers              []string
		mutation             string
		authorized, extended bool
	}{
		{name: "legacy", flag: "1"},
		{name: "policy-only", flag: "1", headers: []string{"effective-policy-v1"}, extended: true},
		{name: "delta-only", flag: "1", headers: []string{"delta-sync-v1"}, authorized: true, extended: true},
		{name: "both", flag: "1", headers: []string{"effective-policy-v1, delta-sync-v1"}, authorized: true, extended: true},
		{name: "reverse", flag: "1", headers: []string{"delta-sync-v1, effective-policy-v1"}, authorized: true, extended: true},
		{name: "unknown", flag: "1", headers: []string{"delta-sync-v1,unknown"}},
		{name: "duplicate-token", flag: "1", headers: []string{"delta-sync-v1,delta-sync-v1"}},
		{name: "repeated-header", flag: "1", headers: []string{"delta-sync-v1", "effective-policy-v1"}},
		{name: "default-off", headers: []string{"delta-sync-v1"}, extended: true},
		{name: "zero-off", flag: "0", headers: []string{"delta-sync-v1"}, extended: true},
		{name: "true-is-not-one", flag: "true", headers: []string{"delta-sync-v1"}, extended: true},
		{name: "schema-three", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.tenants SET schema_version=3 WHERE id=$1`},
		{name: "past-due", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.subscriptions SET status='past_due' WHERE tenant_id=$1`},
		{name: "subscription-suspended", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.subscriptions SET status='suspended' WHERE tenant_id=$1`},
		{name: "tenant-suspended", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.tenants SET status='suspended' WHERE id=$1`},
		{name: "inactive-store", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.stores SET status='inactive' WHERE tenant_id=$1`},
		{name: "no-core-module", flag: "1", headers: []string{"delta-sync-v1"}, extended: true, mutation: `UPDATE core.subscriptions SET overrides='{"modules":[]}' WHERE tenant_id=$1`},
		{name: "active-subscription", flag: "1", headers: []string{"delta-sync-v1"}, authorized: true, extended: true, mutation: `UPDATE core.subscriptions SET status='active' WHERE tenant_id=$1`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CRMF_DELTA_SYNC_ENABLED", tt.flag)
			f.exec(t, `UPDATE core.tenants SET status='trial',schema_version=4 WHERE id=$1`, f.tenant)
			f.exec(t, `UPDATE core.subscriptions SET status='trialing',overrides='{}' WHERE tenant_id=$1`, f.tenant)
			f.exec(t, `UPDATE core.stores SET status='active' WHERE tenant_id=$1`, f.tenant)
			if tt.mutation != "" {
				f.exec(t, tt.mutation, f.tenant)
			}
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				path, body := "/v1/devices/config", ""
				if method == http.MethodPost {
					path, body = "/v1/devices/heartbeat", `{"schema_version":1,"agent_version":"dev","arch":"amd64"}`
					f.exec(t, `UPDATE core.devices SET last_heartbeat_at=NULL WHERE id=$1`, p.DeviceID())
				}
				req, e := http.NewRequestWithContext(f.ctx, method, origin+path, strings.NewReader(body))
				if e != nil {
					t.Fatal(e)
				}
				req.Header.Set("Authorization", "Bearer "+access.Token)
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				for _, value := range tt.headers {
					req.Header.Add(agentcontrol.ConfigCapabilitiesHeader, value)
				}
				response, e := client.Do(req)
				if e != nil {
					t.Fatal(e)
				}
				raw, e := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if e != nil || response.StatusCode != 200 {
					t.Fatalf("%s status=%d err=%v", method, response.StatusCode, e)
				}
				c, e := agentcontrol.DecodeConfig(raw)
				if e != nil || c.CaptureAuthorized != tt.authorized {
					t.Fatalf("%s authorized=%v want=%v err=%v", method, c.CaptureAuthorized, tt.authorized, e)
				}
				if (c.HistoryFrom != nil && c.Realtime != nil) != tt.extended {
					t.Fatal("incorrect extended policy negotiation")
				}
				if !tt.extended {
					installed, e := testlegacyconfig.DecodeConfig(raw)
					if e != nil {
						t.Fatal("installed decoder rejected legacy response", e)
					}
					want, e := json.Marshal(installed)
					if e != nil || !bytes.Equal(raw, append(want, '\n')) {
						t.Fatal("installed config bytes changed")
					}
				}
			}
		})
	}
}
