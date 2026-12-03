package spool

import (
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestInlineMigrationPreservesLegacyAndAttemptBudget(t *testing.T) {
	s, root, first := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	legacy, e := s.PrepareTransfer(ctx, first.ID, target, "hot", "synthetic")
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := lot.Seal(ctx)
	if e != nil {
		t.Fatal(e)
	}
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic", Mode: "snapshot"}
	r, e := s.PrepareInline(ctx, receipt.ID, target, a, 2)
	if e != nil || s.schema != 4 {
		t.Fatal("migration", e)
	}
	if _, e = s.PrepareTransfer(ctx, receipt.ID, target, "hot", "synthetic"); e == nil {
		t.Fatal("inline identity replaced")
	}
	if _, e = s.AdvanceTransfer(ctx, r.TransferRecord, "reserve_attempted", uuid.Nil); e == nil {
		t.Fatal("inline accepted by legacy state machine")
	}
	legacy, e = s.AdvanceTransfer(ctx, legacy, "reserve_attempted", uuid.Nil)
	if e != nil {
		t.Fatal("legacy cannot advance", e)
	}
	r, e = s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
	if e != nil {
		t.Fatal(e)
	}
	stale := r
	r, e = s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.UpdateInline(ctx, stale, "pending", rawprotocol.Processing{}); e == nil {
		t.Fatal("stale intent accepted")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	records, e := reopened.InlineTransfers(ctx)
	if e != nil || len(records) != 1 || records[0] != r {
		t.Fatal("lost durable attempt", e)
	}
	if _, e = reopened.UpdateInline(ctx, r, "pending", rawprotocol.Processing{}); e == nil {
		t.Fatal("budget reset after restart")
	}
	all, e := reopened.Transfers(ctx)
	if e != nil || len(all) != 2 {
		t.Fatal("legacy lost", e)
	}
	found := false
	for _, item := range all {
		if item == legacy {
			found = true
		}
	}
	if !found {
		t.Fatal("legacy changed")
	}
}

func TestInlineMigrationRollback(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic", Mode: "snapshot"}
	if _, e := s.db.ExecContext(ctx, `CREATE TRIGGER stop_inline BEFORE UPDATE OF version ON identity WHEN NEW.version=4 BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`); e != nil {
		t.Fatal(e)
	}
	if _, e := s.PrepareInline(ctx, receipt.ID, transferTarget(), a, 0); e == nil {
		t.Fatal("migration succeeded")
	}
	if e := s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if reopened.schema != 1 {
		t.Fatal("partial migration")
	}
	if got, _, e := reopened.ReadReady(ctx, receipt.ID); e != nil || got != receipt {
		t.Fatal("damaged original", e)
	}
}
