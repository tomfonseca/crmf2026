package spool

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
)

type batchDeadline struct {
	context.Context
	done     chan struct{}
	deadline time.Time
}

func (c *batchDeadline) Done() <-chan struct{} { return c.done }
func (c *batchDeadline) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}
func (c *batchDeadline) Deadline() (time.Time, bool) { return c.deadline, true }

func TestSyncBatchDeadlineNeverLeavesIntermediateLot(t *testing.T) {
	for _, stage := range []string{"begin", "append", "seal", "prepare", "commit", "committed"} {
		t.Run(stage, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "spool")
			s, e := Create(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			target := transferTarget()
			if e = s.EnableSync(t.Context(), target); e != nil {
				t.Fatal(e)
			}
			// Deterministic deadline signal: expire inside the actual local write,
			// without sleeping for the production 90-second preparedCycle timeout.
			ctx := &batchDeadline{Context: t.Context(), done: make(chan struct{}), deadline: time.Now().Add(time.Hour)}
			var expired bool
			s.syncBatchStep = func(at string) {
				if at == stage && !expired {
					expired = true
					close(ctx.done)
				}
			}
			a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", Mode: "delta", ConnectorVersion: "synthetic", WatermarkTo: 1}
			rows := make([]Row, 401)
			for i := range rows {
				rows[i] = row()
			}
			record, e := s.StageSyncBatch(ctx, "2026-04-01", rows, target, a, SyncPatch{})
			if !expired {
				t.Fatal("did not reach cancellation boundary")
			}
			if e != nil {
				report, _ := s.Inspect(t.Context())
				t.Fatalf("deadline interrupted admitted local batch: %v; lots=%+v", e, report.Lots)
			}
			report, e := s.Inspect(t.Context())
			if e != nil || len(report.Lots) != 1 || report.Lots[0].State != "ready" || len(report.Inline) != 1 || record.LocalID != report.Lots[0].ID {
				t.Fatalf("intermediate lot: %+v %v", report, e)
			}
			if e = s.Close(); e != nil {
				t.Fatal(e)
			}
			reopened, e := Open(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer reopened.Close()
			pending, e := reopened.InlineTransfers(t.Context())
			if e != nil || len(pending) != 1 || pending[0].RequestID != record.RequestID {
				t.Fatal(pending, e)
			}
		})
	}
}
