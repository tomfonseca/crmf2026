package spool

import (
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestDurableCycleWindowPreservesReceiptAuthority(t *testing.T) {
	s, root, _ := transferLot(t)
	ctx := t.Context()
	if e := s.EnableSync(ctx, transferTarget()); e != nil {
		t.Fatal(e)
	}
	summary := agentcontrol.SyncTelemetry{IntervalSeconds: 30, Mode: "idle", Cycles: "", DataThrough: "2099-01-01T00:00:00Z"}
	expected := ""
	for i := 0; i < 63; i++ {
		outcome := "aprf"[i%4]
		expected += string(outcome)
		if len(expected) > 40 {
			expected = expected[1:]
		}
		if e := s.SaveSyncTelemetry(ctx, summary, outcome); e != nil {
			t.Fatal(e)
		}
	}
	got, e := s.SyncTelemetry(ctx)
	if e != nil || got.Cycles != expected || got.DataThrough != "" {
		t.Fatalf("summary forged acceptance %+v %v", got, e)
	}
	data, _ := json.Marshal(got)
	if len(data) > 1024 {
		t.Fatal("unbounded summary")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	got, e = ObserveSyncTelemetry(ctx, root, 4)
	if e != nil || got.Cycles != expected || got.DataThrough != "" {
		t.Fatalf("restart %+v %v", got, e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	before, e := reopened.SyncState(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = reopened.SaveSyncTelemetry(ctx, summary, 'x'); e == nil {
		t.Fatal("invalid outcome")
	}
	after, e := reopened.SyncState(ctx)
	if e != nil || before.Telemetry.Cycles != after.Telemetry.Cycles {
		t.Fatal("invalid write mutated summary")
	}
}
