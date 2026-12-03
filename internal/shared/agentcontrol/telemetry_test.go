package agentcontrol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTelemetryVersionedStrictAndUnknownNotZero(t *testing.T) {
	h := Heartbeat{Schema: 2, AgentVersion: "dev", Arch: "386", Telemetry: &Telemetry{}}
	b, _ := json.Marshal(h)
	got, e := DecodeHeartbeat(b)
	if e != nil || got.Telemetry == nil || got.Telemetry.Disk != nil || got.Telemetry.Spool != nil || !strings.Contains(string(b), `"db_reachable":null`) {
		t.Fatal("unknown converted to zero/healthy", e)
	}
	known := h
	known.Telemetry = &Telemetry{Disk: &DiskUsage{Total: 100, Free: 0, Available: 0}, Spool: &SpoolUsage{}}
	b, _ = json.Marshal(known)
	if _, e = DecodeHeartbeat(b); e != nil {
		t.Fatal("measured zero refused", e)
	}
	baseline, _ := json.Marshal(h)
	for _, bad := range []string{
		strings.Replace(string(baseline), `"telemetry":{`, `"telemetry":{"url":"secret",`, 1),
		strings.Replace(string(baseline), `"db_reachable":null`, `"db_reachable":true`, 1),
		strings.Replace(string(baseline), `"windows_version":null`, `"windows_version":"USER/SECRET"`, 1),
		strings.Replace(string(baseline), `"disk":null`, `"disk":{"total_bytes":10,"free_bytes":11,"available_bytes":0}`, 1),
		strings.Replace(string(baseline), `"spool":null`, `"spool":{"total_bytes":0,"artifact_bytes":0,"lots":1,"reading":0,"ready":0,"abandoned":0,"prepared":0,"uncertain":0,"raw_received":0}`, 1),
		strings.Replace(string(baseline), `"schema_version":2`, `"schema_version":1`, 1),
		strings.Replace(string(baseline), `"disk":null`, `"disk":{"total_bytes":0,"total_bytes":0,"free_bytes":0,"available_bytes":0}`, 1),
		strings.Replace(string(baseline), `"disk":null`, `"disk":{"total_bytes":null,"free_bytes":0,"available_bytes":0}`, 1),
	} {
		if _, e = DecodeHeartbeat([]byte(bad)); e == nil {
			t.Fatal("unsafe telemetry accepted", bad)
		}
	}
	if _, e = DecodeHeartbeat([]byte(`{"schema_version":1,"agent_version":"dev","arch":"amd64"}`)); e != nil {
		t.Fatal("legacy heartbeat broken", e)
	}
}
