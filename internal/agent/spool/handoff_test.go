package spool

import (
	"github.com/crmf/crmf/internal/batchmeta"
	"testing"
)

func TestHandoffWaitsForUnannouncedAndPendingHotLot(t *testing.T) {
	s, _, receipt := transferLot(t)
	defer s.Close()
	ctx := t.Context()
	target := transferTarget()
	if e := s.EnableSync(ctx, target); e != nil {
		t.Fatal(e)
	}
	if ready, e := s.HandOffCold(ctx, "2026-04-01", "2026-04-03"); e != nil || ready {
		t.Fatal("unannounced hot lot ignored", e)
	}
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", Mode: "delta", WindowFrom: "2026-04-01", WindowTo: "2026-04-01", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, ConnectorVersion: "synthetic", WatermarkTo: 1001}
	if _, e := s.PrepareInline(ctx, receipt.ID, target, a, 5); e != nil {
		t.Fatal(e)
	}
	if ready, e := s.HandOffCold(ctx, "2026-04-01", "2026-04-03"); e != nil || ready {
		t.Fatal("pending hot lot ignored", e)
	}
}
