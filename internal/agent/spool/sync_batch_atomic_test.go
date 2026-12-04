package spool

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
)

func atomicBatchFixture(t *testing.T) (*Store, string, TransferTarget, batchmeta.Announcement) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "spool")
	s, e := Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	target := transferTarget()
	if e = s.EnableSync(t.Context(), target); e != nil {
		t.Fatal(e)
	}
	a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", Mode: "delta", ConnectorVersion: "synthetic", WatermarkTo: 1}
	return s, root, target, a
}

func TestSyncBatchCanceledBeforeAdmissionWritesNothing(t *testing.T) {
	s, root, target, a := atomicBatchFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := s.StageSyncBatch(ctx, "2026-04-01", []Row{row()}, target, a, SyncPatch{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	files, _ := filepath.Glob(filepath.Join(root, "*.parquet"))
	report, e := s.Inspect(t.Context())
	if e != nil || len(files) != 0 || len(report.Lots) != 0 {
		t.Fatal(files, report, e)
	}
}

func TestSyncBatchCatalogueAndIntentCommitTogether(t *testing.T) {
	s, root, target, a := atomicBatchFixture(t)
	observer, e := sql.Open("sqlite", filepath.Join(root, "state.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer observer.Close()
	s.syncBatchStep = func(step string) {
		if step != "commit" && step != "committed" {
			return
		}
		var lots, transfers, inline, intents int
		if e := observer.QueryRow(`SELECT (SELECT count(*) FROM lots),(SELECT count(*) FROM transfers),(SELECT count(*) FROM inline_transfers),(SELECT count(*) FROM sync_intents)`).Scan(&lots, &transfers, &inline, &intents); e != nil {
			t.Fatal(e)
		}
		want := 0
		if step == "committed" {
			want = 1
		}
		if lots != want || transfers != want || inline != want || intents != want {
			t.Fatalf("partial visibility %s: %d %d %d %d", step, lots, transfers, inline, intents)
		}
	}
	if _, e = s.StageSyncBatch(t.Context(), "2026-04-01", []Row{row()}, target, a, SyncPatch{}); e != nil {
		t.Fatal(e)
	}
}

func TestSyncBatchConfirmedRollbackRemovesOnlyNewArtifact(t *testing.T) {
	s, root, target, a := atomicBatchFixture(t)
	first, e := s.StageSyncBatch(t.Context(), "2026-04-01", []Row{row()}, target, a, SyncPatch{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`CREATE TRIGGER reject_new_intent BEFORE INSERT ON sync_intents BEGIN SELECT RAISE(ABORT,'synthetic local failure'); END`); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StageSyncBatch(t.Context(), "2026-04-01", []Row{row()}, target, a, SyncPatch{}); e == nil {
		t.Fatal("lost failure")
	}
	report, e := s.Inspect(t.Context())
	files, _ := filepath.Glob(filepath.Join(root, "*.parquet"))
	if e != nil || len(report.Lots) != 1 || len(report.Inline) != 1 || report.Lots[0].ID != first.LocalID || len(files) != 1 {
		t.Fatal(report, files, e)
	}
	if _, e = s.db.Exec("DROP TRIGGER reject_new_intent"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.StageSyncBatch(t.Context(), "2026-04-01", []Row{row()}, target, a, SyncPatch{}); e != nil {
		t.Fatal("rollback poisoned queue", e)
	}
}
