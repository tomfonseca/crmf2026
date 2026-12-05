//go:build integration && linux

package deviceauth_test

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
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
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	h.Schema = 4
	h.Telemetry.Inventory = &machineinfo.Report{Schema: 1}
	h.Telemetry.Sync = &agentcontrol.SyncTelemetry{IntervalSeconds: 30, Mode: "idle", Cycles: ""}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal("v4 persistence", e)
	}
	var v4 bool
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version=4 AND telemetry->'sync'->>'mode'='idle' AND NOT(telemetry->'sync'?'history') FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&v4); e != nil || !v4 {
		t.Fatal("v4 absent/unknown history", e)
	}
	f.exec(t, `UPDATE core.devices SET last_heartbeat_at=clock_timestamp()-interval '61 seconds' WHERE id=$1`, p.DeviceID())
	h.Schema = 5
	h.Telemetry.Sync.Failures = []agentcontrol.SyncFailure{{At: "2026-12-04T12:00:00Z", Track: "cold", Stage: "cold_send", Reason: "http_429", Day: "2026-12-02"}}
	h.Telemetry.Sync.Cycles = "f"
	h.Telemetry.Sync.CycleLog = []agentcontrol.SyncCycle{{At: "2026-12-04T12:00:00Z", MS: 100, Result: "f"}}
	h.Telemetry.Sync.HistoryDays = []agentcontrol.SyncDay{{Day: "2026-12-02", Result: "failed", At: "2026-12-04T12:00:00Z"}}
	if _, e := f.service.Heartbeat(f.ctx, access.Token, h); e != nil {
		t.Fatal("v5 persistence", e)
	}
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version=5 AND telemetry->'sync'->'failures'->0->>'reason'='http_429' AND telemetry->'sync'->'cycle_log'->0->>'result'='f' AND telemetry->'sync'->'history_days'->0->>'result'='failed' FROM core.device_observations WHERE device_id=$1`, p.DeviceID()).Scan(&v4); e != nil || !v4 {
		t.Fatal("v5 lost details", e)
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
