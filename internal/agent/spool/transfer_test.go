package spool

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func transferTarget() TransferTarget {
	return TransferTarget{Origin: "https://receiver.invalid", Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}}
}
func transferLot(t *testing.T) (*Store, string, Receipt) {
	t.Helper()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(ctx, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	if e = lot.Append(ctx, []Row{row()}); e != nil {
		t.Fatal(e)
	}
	receipt, e := lot.Seal(ctx)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, root, receipt
}
func TestTransferPreparationPinsIdentityAndSurvivesReopen(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	r, e := s.PrepareTransfer(ctx, receipt.ID, target, "hot", "synthetic-raw-1")
	if e != nil || r.RequestID == uuid.Nil || r.BatchID != uuid.Nil || r.State != "prepared" {
		t.Fatal("preparation", e)
	}
	if _, e = s.PrepareTransfer(ctx, receipt.ID, target, "hot", "synthetic-raw-1"); e == nil {
		t.Fatal("request identity replaced")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	records, e := reopened.Transfers(ctx)
	if e != nil || len(records) != 1 || records[0] != r {
		t.Fatal("durable preparation", e)
	}
	r, e = reopened.AdvanceTransfer(ctx, r, "reserve_attempted", uuid.Nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reopened.AdvanceTransfer(ctx, r, "prepared", uuid.Nil); e == nil {
		t.Fatal("uncertain reservation reset")
	}
	r, e = reopened.AdvanceTransfer(ctx, r, "reserved", uuid.New())
	if e != nil {
		t.Fatal(e)
	}
	r, e = reopened.AdvanceTransfer(ctx, r, "upload_attempted", r.BatchID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reopened.AdvanceTransfer(ctx, r, "reserved", r.BatchID); e == nil {
		t.Fatal("uncertain upload reset")
	}
	r, e = reopened.AdvanceTransfer(ctx, r, "raw_received", r.BatchID)
	if e != nil {
		t.Fatal(e)
	}
	got, _, e := reopened.ReadReady(ctx, receipt.ID)
	if e != nil || got != receipt || !got.LocalOnly {
		t.Fatal("transfer deleted/changed capture", e)
	}
	report, e := reopened.Inspect(ctx)
	if e != nil || len(report.Transfers) != 1 || report.Transfers[0] != r {
		t.Fatal("operator inspection missing transfer state", e)
	}
	lot, e := reopened.Begin(ctx, "2026-04-02")
	if e != nil {
		t.Fatal(e)
	}
	if e = lot.Append(ctx, []Row{row()}); e != nil {
		t.Fatal(e)
	}
	second, e := lot.Seal(ctx)
	if e != nil {
		t.Fatal(e)
	}
	changed := target
	changed.DeviceID = uuid.New()
	if _, e = reopened.PrepareTransfer(ctx, second.ID, changed, "hot", "synthetic-raw-1"); e == nil {
		t.Fatal("spool adopted replacement identity")
	}
	if _, e = reopened.PrepareTransfer(ctx, second.ID, target, "hot", "synthetic-raw-1"); e != nil {
		t.Fatal("original target refused", e)
	}
}
func TestTransferMigrationFailureIsAtomicAndHandleStaysUncertain(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	if _, e := s.db.ExecContext(ctx, `CREATE TRIGGER stop_transfer BEFORE UPDATE OF version ON identity WHEN NEW.version=3 BEGIN SELECT RAISE(ABORT,'synthetic migration failure'); END`); e != nil {
		t.Fatal(e)
	}
	if _, e := s.PrepareTransfer(ctx, receipt.ID, transferTarget(), "hot", "synthetic-raw-1"); e == nil {
		t.Fatal("failed migration claimed success")
	}
	if _, _, e := s.ReadReady(ctx, receipt.ID); e == nil {
		t.Fatal("uncertain handle reused")
	}
	if e := s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal("rollback changed original state", e)
	}
	defer reopened.Close()
	if reopened.schema != 1 {
		t.Fatal("migration partially committed")
	}
	got, _, e := reopened.ReadReady(ctx, receipt.ID)
	if e != nil || got != receipt {
		t.Fatal("migration damaged source", e)
	}
}
func TestTransferCancellationAndAbandonmentRemainIndependent(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := s.PrepareTransfer(canceled, receipt.ID, target, "hot", "synthetic-raw-1"); e == nil {
		t.Fatal("canceled preparation succeeded")
	}
	r, e := s.PrepareTransfer(ctx, receipt.ID, target, "hot", "synthetic-raw-1")
	if e != nil {
		t.Fatal(e)
	}
	lot, e := s.Begin(ctx, "2026-04-02")
	if e != nil {
		t.Fatal(e)
	}
	if e = lot.Stop(); e != nil {
		t.Fatal(e)
	}
	report, e := s.Inspect(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var token string
	for _, l := range report.Lots {
		if l.ID == lot.id {
			token = l.AbandonToken
		}
	}
	if _, e = s.Abandon(ctx, lot.id, token); e != nil {
		t.Fatal(e)
	}
	if s.schema != 3 {
		t.Fatal("abandonment downgraded transfer schema")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	records, e := reopened.Transfers(ctx)
	if e != nil || len(records) != 1 || records[0] != r {
		t.Fatal("abandonment erased transfer", e)
	}
}
