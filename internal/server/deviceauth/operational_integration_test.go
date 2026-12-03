//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

func TestOperationalConfigRealPlanOverrideClockAndPausedIdentity(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	before := time.Now().Add(-2 * time.Second)
	config, e := f.service.Configuration(f.ctx, access.Token)
	if e != nil || !config.Valid() || config.DeviceID != p.DeviceID() || config.HotInterval == nil || *config.HotInterval != 5400 || config.CaptureAuthorized || config.ConnectorAvailable || len(config.Commands) != 0 || config.ServerTime.Before(before) || config.ServerTime.After(time.Now().Add(2*time.Second)) {
		t.Fatal("invalid original configuration", e)
	}
	if !config.SessionExpires.Equal(access.ExpiresAt) {
		t.Fatal("foreign session clock")
	}
	stable, e := f.service.Configuration(f.ctx, access.Token)
	if e != nil || config.Version != stable.Version {
		t.Fatal("clock changed stable version")
	}
	f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":7200}' WHERE tenant_id=$1`, f.tenant)
	next, e := f.service.Configuration(f.ctx, access.Token)
	if e != nil || next.HotInterval == nil || *next.HotInterval != 7200 || next.Version == config.Version {
		t.Fatal("live override ignored", e)
	}
	f.exec(t, `UPDATE core.tenants SET status='suspended' WHERE id=$1`, f.tenant)
	f.exec(t, `UPDATE core.stores SET status='inactive' WHERE id=$1`, f.store)
	paused, e := f.service.Configuration(f.ctx, access.Token)
	if e != nil || paused.CaptureAuthorized || paused.DeviceID != p.DeviceID() {
		t.Fatal("billing/store state confused with revocation", e)
	}
	h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "1.0.0", Arch: "amd64"}
	if _, e = f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal("paused live identity cannot report presence", e)
	}
	f.exec(t, `UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1`, p.DeviceID())
	if _, e = f.service.Configuration(f.ctx, access.Token); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("revoked identity observed config")
	}
}
func TestOperationalHeartbeatCadencePreservesBindingAndUnknownMetadata(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	f.exec(t, `UPDATE core.devices SET last_error='synthetic-existing-diagnostic' WHERE id=$1`, p.DeviceID())
	h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "1.2.3", Arch: "386"}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal(e)
	}
	h.AgentVersion = "1.2.4"
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); !errors.Is(e, deviceauth.ErrRate) {
		t.Fatal("heartbeat cadence bypass", e)
	}
	var version, arch, diagnostic string
	var key []byte
	var at time.Time
	if e := f.admin.QueryRow(f.ctx, `SELECT agent_version,arch,last_error,public_key,last_heartbeat_at FROM core.devices WHERE id=$1`, p.DeviceID()).Scan(&version, &arch, &diagnostic, &key, &at); e != nil || version != "1.2.3" || arch != "386" || diagnostic != "synthetic-existing-diagnostic" || !bytes.Equal(key, f.public) || at.IsZero() {
		t.Fatal("denied write changed presence/binding", e)
	}
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal("next new observation refused", e)
	}
	f.exec(t, `UPDATE core.device_sessions SET issued_at=clock_timestamp()-interval '2 minutes',expires_at=clock_timestamp()-interval '1 second' WHERE device_id=$1`, p.DeviceID())
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("expired session wrote presence", e)
	}
}
func TestOperationalRealTLSClientPostgresAndGuards(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	ingress, e := httpapi.NewDeviceOperationalHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, tlsClient := boundedDeviceTLS(t, ingress)
	roots := tlsClient.Transport.(*http.Transport).TLSClientConfig.RootCAs
	client, e := deviceclient.NewOperational(deviceclient.Config{Origin: origin, RootCAs: roots}, rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()})
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	if c, e := client.Configuration(f.ctx, access.Token); e != nil || c.CaptureAuthorized {
		t.Fatal("real bounded config failed", e)
	}
	if _, e := client.Heartbeat(f.ctx, access.Token, agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "amd64"}); e != nil {
		t.Fatal("real heartbeat failed", e)
	}
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	if _, e := client.Heartbeat(f.ctx, access.Token, agentcontrol.Heartbeat{Schema: 2, AgentVersion: "dev", Arch: "386", Telemetry: &agentcontrol.Telemetry{Disk: &agentcontrol.DiskUsage{Total: 100, Free: 0, Available: 0}}}); e != nil {
		t.Fatal("real TLS v2 heartbeat failed", e)
	}
	var measuredZero bool
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version=2 AND telemetry->'disk'->>'free_bytes'='0' AND telemetry->'db_reachable'='null'::jsonb FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&measuredZero); e != nil || !measuredZero {
		t.Fatal("TLS v2 snapshot missing or unknown changed to true", e)
	}
	for _, test := range []struct {
		path, header, value, body string
		want                      int
	}{
		{"/v1/devices/config", "Origin", "https://browser.invalid", "", 403},
		{"/v1/devices/config?tenant_id=other", "", "", "", 400},
		{"/v1/devices/heartbeat", "Content-Type", "application/json", `{"schema_version":1,"agent_version":"dev","arch":"386","tenant_id":"other"}`, 400},
		{"/v1/devices/heartbeat", "Content-Type", "application/json", `{"schema_version":1,"agent_version":"dev","arch":"386","agent_version":"1.0.0"}`, 400},
	} {
		method := "GET"
		if test.body != "" {
			method = "POST"
		}
		req, e := http.NewRequestWithContext(f.ctx, method, origin+test.path, strings.NewReader(test.body))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+access.Token)
		if test.header != "" {
			req.Header.Set(test.header, test.value)
		}
		res, e := tlsClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if e != nil || res.StatusCode != test.want || res.Header.Get("Cache-Control") != "no-store" || len(res.Cookies()) != 0 || bytes.Contains(data, []byte(access.Token)) {
			t.Fatal("machine guard failed", res.StatusCode, test.want)
		}
	}
}
func TestOperationalMissingPlanIsUnknownNotZeroAndBadOverrideFails(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":null}' WHERE tenant_id=$1`, f.tenant)
	if _, e := f.service.Configuration(f.ctx, access.Token); e == nil {
		t.Fatal("invalid override defaulted")
	}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "386"}); e == nil {
		t.Fatal("invalid configuration acknowledged a heartbeat")
	}
	var untouched bool
	if e := f.admin.QueryRow(f.ctx, `SELECT last_heartbeat_at IS NULL AND agent_version IS NULL FROM core.devices WHERE id=$1`, p.DeviceID()).Scan(&untouched); e != nil || !untouched {
		t.Fatal("callback failure committed partial telemetry", e)
	}
	f.exec(t, `DELETE FROM core.subscriptions WHERE tenant_id=$1`, f.tenant)
	config, e := f.service.Configuration(f.ctx, access.Token)
	if e != nil || config.HotInterval != nil || config.HistoryFrom != nil || config.Realtime != nil || config.CaptureAuthorized {
		t.Fatal("absent interval invented", e)
	}
}
