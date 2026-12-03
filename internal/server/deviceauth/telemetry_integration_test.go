//go:build integration && linux

package deviceauth_test

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestDeviceTelemetryCurrentRowLegacyClearAndAtomicRollback(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	win := "10.0.19045"
	h := agentcontrol.Heartbeat{Schema: 2, AgentVersion: "dev", Arch: "386", Telemetry: &agentcontrol.Telemetry{WindowsVersion: &win, Disk: &agentcontrol.DiskUsage{Total: 1000, Free: 500, Available: 400}, Spool: &agentcontrol.SpoolUsage{TotalBytes: 100}}}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal(e)
	}
	var data []byte
	var same bool
	if e := f.core.QueryRow(f.ctx, `SELECT telemetry,heartbeat_at=(SELECT last_heartbeat_at FROM core.devices WHERE id=$1) FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&data, &same); e != nil || !same {
		t.Fatal("non-atomic observation clock", e)
	}
	var got agentcontrol.Telemetry
	if json.Unmarshal(data, &got) != nil || got.WindowsVersion == nil || *got.WindowsVersion != win || got.DBReachable != nil {
		t.Fatal("snapshot corrupted or fabricated")
	}
	if _, e := f.core.Exec(f.ctx, `DELETE FROM core.device_observations WHERE device_id=$1`, p.DeviceID()); e == nil {
		t.Fatal("runtime can delete device observation")
	}
	// Legacy producers explicitly clear unavailable newer samples; no stale health.
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	h.Schema = 1
	h.Telemetry = nil
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal(e)
	}
	var cleared bool
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version=1 AND telemetry IS NULL FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&cleared); e != nil || !cleared {
		t.Fatal("legacy inherited stale snapshot", e)
	}
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	f.exec(t, `UPDATE core.subscriptions SET overrides='{"sync_interval_seconds":0}'::jsonb WHERE tenant_id=$1`, f.tenant)
	h.Schema = 2
	h.Telemetry = &agentcontrol.Telemetry{}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e == nil {
		t.Fatal("invalid plan acknowledged")
	}
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version=1 AND telemetry IS NULL FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&cleared); e != nil || !cleared {
		t.Fatal("failed transaction replaced telemetry", e)
	}
}
