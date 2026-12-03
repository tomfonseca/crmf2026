package spool

import "testing"

func TestTransferSchemaAbandonmentAllowsFreshCaptureWithoutDowngrade(t *testing.T) {
	s, _, receipt := transferLot(t)
	ctx := t.Context()
	if _, e := s.PrepareTransfer(ctx, receipt.ID, transferTarget(), "hot", "synthetic-raw-1"); e != nil {
		t.Fatal(e)
	}
	incomplete, e := s.Begin(ctx, "2026-04-02")
	if e != nil {
		t.Fatal(e)
	}
	if incomplete.Stop() != nil {
		t.Fatal("stop")
	}
	before, e := s.Inspect(ctx)
	if e != nil || len(before.Lots) != 2 {
		t.Fatal("inspect")
	}
	old := before.Lots[1]
	if _, e = s.Abandon(ctx, old.ID, old.AbandonToken); e != nil {
		t.Fatal(e)
	}
	next, e := s.Begin(ctx, "2026-04-02")
	if e != nil {
		t.Fatal("v3 abandonment blocked a fresh snapshot", e)
	}
	if next.Stop() != nil {
		t.Fatal("stop next")
	}
	report, e := s.Inspect(ctx)
	if e != nil || s.schema != 3 || len(report.Lots) != 3 || report.Lots[1].ID != old.ID || report.Lots[1].State != "abandoned" || report.Lots[2].Sequence <= old.Sequence || report.Lots[2].ID == old.ID {
		t.Fatal("identity/state/sequence changed")
	}
}
