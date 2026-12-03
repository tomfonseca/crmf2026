package spool

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func syncInline(t *testing.T, s *Store, receipt Receipt, target TransferTarget) InlineRecord {
	t.Helper()
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic", Mode: "delta", WatermarkTo: 1}
	r, e := s.PrepareInline(t.Context(), receipt.ID, target, a, 5)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestSyncRetentionAndDeletionJournalRecovery(t *testing.T) {
	for _, crash := range []bool{false, true} {
		t.Run(map[bool]string{false: "retention", true: "journal"}[crash], func(t *testing.T) {
			s, root, receipt := transferLot(t)
			ctx := t.Context()
			target := transferTarget()
			if e := s.EnableSync(ctx, target); e != nil {
				t.Fatal(e)
			}
			r := syncInline(t, s, receipt, target)
			r, e := s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
			if e != nil {
				t.Fatal(e)
			}
			p := rawprotocol.Processing{Receipt: rawprotocol.Status{Identity: target.Identity, BatchID: uuid.New(), RequestID: r.RequestID, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: r.Announcement}}
			if _, e = s.UpdateInline(ctx, r, "processed", p); e == nil {
				t.Fatal("processed=false accepted")
			}
			p.Processed = true
			if _, e = s.UpdateInline(ctx, r, "processed", p); e != nil {
				t.Fatal(e)
			}
			if e = s.ConfirmSync(ctx, r.LocalID); e != nil {
				t.Fatal(e)
			}
			if e = s.PruneSync(ctx, time.Now().Add(23*time.Hour)); e != nil {
				t.Fatal(e)
			}
			if _, _, e = s.ReadReady(ctx, r.LocalID); e != nil {
				t.Fatal("early retention", e)
			}
			newLot := func() Receipt {
				lot, e := s.Begin(ctx, "2026-04-01")
				if e != nil {
					t.Fatal(e)
				}
				v, e := lot.Seal(ctx)
				if e != nil {
					t.Fatal(e)
				}
				return v
			}
			pending := syncInline(t, s, newLot(), target)
			inspection := syncInline(t, s, newLot(), target)
			if _, e = s.UpdateInline(ctx, inspection, "inspection", rawprotocol.Processing{}); e != nil {
				t.Fatal(e)
			}
			legacy, e := s.PrepareTransfer(ctx, newLot().ID, target, "hot", "synthetic")
			if e != nil {
				t.Fatal(e)
			}
			if crash {
				if _, e = s.db.ExecContext(ctx, "INSERT INTO sync_gc VALUES(?)", r.LocalID); e != nil {
					t.Fatal(e)
				}
				// Simulate interruption after unlink, before catalogue cleanup.
				if e = os.Remove(filepath.Join(root, r.LocalID+".parquet")); e != nil {
					t.Fatal(e)
				}
				if e = s.Close(); e != nil {
					t.Fatal(e)
				}
				s, e = Open(ctx, root, 4)
				if e != nil {
					t.Fatal("journal not recovered", e)
				}
				defer s.Close()
			} else if e = s.PruneSync(ctx, time.Now().Add(25*time.Hour)); e != nil {
				t.Fatal(e)
			}
			records, e := s.Transfers(ctx)
			if e != nil || len(records) != 3 {
				t.Fatal("wrong retention targets", len(records), e)
			}
			for _, id := range []string{pending.LocalID, inspection.LocalID, legacy.LocalID} {
				if _, _, e = s.ReadReady(ctx, id); e != nil {
					t.Fatal("unsafe deletion", e)
				}
			}
			if _, e = os.Lstat(filepath.Join(root, r.LocalID+".parquet")); !os.IsNotExist(e) {
				t.Fatal("processed artifact retained")
			}
		})
	}
}
