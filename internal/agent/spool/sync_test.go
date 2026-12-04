package spool

import (
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"testing"
)

func TestSyncCheckpointRequiresProcessedAndSurvivesRestart(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	if e := s.EnableSync(ctx, target); e != nil {
		t.Fatal(e)
	}
	if e := s.SaveSyncObservation(ctx, "2026-04-01", nil); e != nil {
		t.Fatal(e)
	}
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic", Mode: "delta", WatermarkFrom: 0, WatermarkTo: 1001}
	r, e := s.PrepareInline(ctx, receipt.ID, target, a, 5)
	if e != nil {
		t.Fatal(e)
	}
	hour := 10
	sum := rawsales.Checksum{Count: 1001, Sum: 123}
	if e = s.StageSync(ctx, r.LocalID, SyncPatch{Day: "2026-04-01", Hour: &hour, Sum: sum}); e != nil {
		t.Fatal(e)
	}
	sample := agentcontrol.SyncTelemetry{IntervalSeconds: 60, Mode: "delta", DataThrough: "2026-04-01T14:00:00Z", ERPLastReadAt: "2026-04-01T14:00:00Z"}
	if e := s.SaveSyncTelemetry(ctx, sample, 'p'); e != nil {
		t.Fatal(e)
	}
	if s.ConfirmSync(ctx, r.LocalID) == nil {
		t.Fatal("pending advanced checkpoint")
	}
	st, _ := s.SyncState(ctx)
	if st.ReadThrough != "" || st.Watermark != 0 || st.Hours[st.Day][hour].Known {
		t.Fatal("unconfirmed state advanced")
	}
	r, e = s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
	if e != nil {
		t.Fatal(e)
	}
	p := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: target.Identity, BatchID: uuid.New(), RequestID: r.RequestID, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: a}}
	if _, e = s.UpdateInline(ctx, r, "processed", p); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if e = reopened.ConfirmSync(ctx, r.LocalID); e != nil {
		t.Fatal(e)
	}
	if e = reopened.ConfirmSync(ctx, r.LocalID); e != nil {
		t.Fatal("not idempotent", e)
	}
	st, e = reopened.SyncState(ctx)
	if e != nil || st.ReadThrough != "" || st.Watermark != 1001 || st.Hours[st.Day][hour].Sum != sum {
		t.Fatal("checkpoint lost", e)
	}
}
