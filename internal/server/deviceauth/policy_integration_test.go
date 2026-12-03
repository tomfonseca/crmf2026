//go:build integration && linux

package deviceauth_test

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/installprotocol"
)

func TestOperationalEffectiveHistoryAndRealtimePlanChanges(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	previous := ""
	for _, tt := range []struct {
		months   int
		realtime bool
		interval int
	}{
		{6, false, 5400}, {12, false, 5400}, {12, true, 5400}, {6, true, 10},
	} {
		modules := []string{"core"}
		if tt.realtime {
			modules = append(modules, "realtime")
		}
		f.exec(t, `UPDATE core.plans SET history_months=$2,modules=$3,sync_interval_seconds=$4
 WHERE id=(SELECT plan_id FROM core.subscriptions WHERE tenant_id=$1)`, f.tenant, tt.months, modules, tt.interval)
		f.exec(t, `UPDATE core.devices SET last_heartbeat_at=NULL WHERE id=$1`, p.DeviceID())
		config, e := f.service.HeartbeatWithCapabilities(f.ctx, access.Token, agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "amd64"}, agentcontrol.ConfigCapabilities{EffectivePolicy: true})
		if e != nil {
			t.Fatal(e)
		}
		var want string
		if e = f.admin.QueryRow(f.ctx, `SELECT to_char(date_trunc('month', clock_timestamp() AT TIME ZONE 'America/Sao_Paulo') - make_interval(months => $1), 'YYYY-MM-DD')`, tt.months).Scan(&want); e != nil {
			t.Fatal(e)
		}
		if !config.Valid() || config.HistoryFrom == nil || *config.HistoryFrom != want || config.Realtime == nil || *config.Realtime != tt.realtime || config.HotInterval == nil || *config.HotInterval != tt.interval || config.Version == previous {
			t.Fatalf("effective plan not reflected in heartbeat: %+v", config)
		}
		previous = config.Version
		raw, e := json.Marshal(config)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = agentcontrol.DecodeConfig(raw); e != nil {
			t.Fatal("agent decoder rejected central config", e)
		}
	}
	// Subscription overrides must use the same effective parser as the interval.
	f.exec(t, `UPDATE core.subscriptions SET overrides='{"history_months":12,"modules":["core"],"sync_interval_seconds":60}' WHERE tenant_id=$1`, f.tenant)
	config, e := f.service.ConfigurationWithCapabilities(f.ctx, access.Token, agentcontrol.ConfigCapabilities{EffectivePolicy: true})
	if e != nil || config.HistoryFrom == nil || config.Realtime == nil || *config.Realtime || config.HotInterval == nil || *config.HotInterval != 60 || config.Version == previous {
		t.Fatal("effective override ignored", e)
	}
	var want string
	if e = f.admin.QueryRow(f.ctx, `SELECT to_char(date_trunc('month', clock_timestamp() AT TIME ZONE 'America/Sao_Paulo') - interval '12 months', 'YYYY-MM-DD')`).Scan(&want); e != nil || *config.HistoryFrom != want {
		t.Fatal("history override ignored", e)
	}
}

func TestInstallationPrevalidationAcceptsTenSecondProfile(t *testing.T) {
	f := setup(t)
	reserveInstaller(t, f, 4)
	f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":10,"modules":["core","realtime"]}' WHERE tenant_id=$1`, f.tenant)
	d, e := f.service.PrevalidateInstallation(f.ctx, f.ip, f.code)
	if e != nil || d.HotInterval != 10 {
		t.Fatal("ten-second installer profile refused", e)
	}
	raw, e := json.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = installprotocol.DecodeDestination(raw); e != nil {
		t.Fatal("installer decoder rejected ten-second profile", e)
	}
}
