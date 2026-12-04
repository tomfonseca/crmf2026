package spool

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestFreshnessCheckpointOnlyAdvancesForCompletedAcceptedCycles(t *testing.T) {
	s, _, _ := transferLot(t)
	ctx := t.Context()
	if e := s.EnableSync(ctx, transferTarget()); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		outcome    byte
		read, want string
	}{
		{'a', "2026-04-01T14:00:00Z", "2026-04-01T14:00:00Z"},
		{'p', "2026-04-01T15:00:00Z", "2026-04-01T15:00:00Z"},
		{'r', "2026-04-01T16:00:00Z", "2026-04-01T15:00:00Z"},
		{'f', "2026-04-01T17:00:00Z", "2026-04-01T15:00:00Z"},
		{'a', "2026-04-01T13:00:00Z", "2026-04-01T15:00:00Z"},
	} {
		sample := agentcontrol.SyncTelemetry{IntervalSeconds: 60, Mode: "idle", DataThrough: tc.read, ERPLastReadAt: tc.read}
		if e := s.SaveSyncTelemetry(ctx, sample, tc.outcome); e != nil {
			t.Fatal(e)
		}
		got, e := s.SyncTelemetry(ctx)
		if e != nil || got.DataThrough != tc.want {
			t.Fatalf("%c: %+v %v", tc.outcome, got, e)
		}
	}
}
func TestLegacySaleTimeIsNotReusedAsReadFreshness(t *testing.T) {
	s, root, _ := transferLot(t)
	ctx := t.Context()
	if e := s.EnableSync(ctx, transferTarget()); e != nil {
		t.Fatal(e)
	}
	var data string
	if e := s.db.QueryRowContext(ctx, "SELECT state FROM sync_state WHERE singleton=1").Scan(&data); e != nil {
		t.Fatal(e)
	}
	var state map[string]any
	if e := json.Unmarshal([]byte(data), &state); e != nil {
		t.Fatal(e)
	}
	state["DataThrough"] = "2099-01-01T00:00:00Z"
	state["Telemetry"] = agentcontrol.SyncTelemetry{IntervalSeconds: 60, Mode: "delta", DataThrough: "2099-01-01T00:00:00Z", Cycles: "p"}
	raw, _ := json.Marshal(state)
	if _, e := s.db.ExecContext(ctx, "UPDATE sync_state SET state=? WHERE singleton=1", string(raw)); e != nil {
		t.Fatal(e)
	}
	if e := s.Close(); e != nil {
		t.Fatal(e)
	}
	got, e := ObserveSyncTelemetry(ctx, root, 4)
	if e != nil || got.DataThrough != "" {
		t.Fatalf("legacy sale checkpoint leaked %+v %v", got, e)
	}
}
