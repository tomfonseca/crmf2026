package history

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
)

// Synthetic reproduction of the authorized read-only lab evidence:
// v6, day=2026-12-02, part=1, row_count=0, attempts=20, received=0.
// Never copy ERP payloads or installation identities into a fixture.
func TestLegacyExhaustedPartRetriesAfterReopen(t *testing.T) {
	for name, attempts := range map[string]int{"legacy_20": 20, "saturated_x86": 2147483647} {
		t.Run(name, func(t *testing.T) {
			r, p, root := fixture(t)
			p.fail = true
			if _, e := r.Step(t.Context(), "2026-12-04", "2026-12-01"); e == nil {
				t.Fatal("expected lost response")
			}
			summary, e := r.Local.SyncTelemetry(t.Context())
			if e != nil || len(summary.Failures) != 1 || len(summary.HistoryDays) != 1 || summary.HistoryDays[0].Result != "failed" || summary.Failures[0].Track != "cold" {
				t.Fatalf("missing cold detail %+v %v", summary, e)
			}
			before, e := r.Local.ReadHistoryPart(t.Context(), "2026-12-02", 1)
			if e != nil {
				t.Fatal(e)
			}
			if e = r.Local.Close(); e != nil {
				t.Fatal(e)
			}
			db, e := sql.Open("sqlite", filepath.Join(root, "state.db"))
			if e != nil {
				t.Fatal(e)
			}
			if _, e = db.Exec("UPDATE history_parts SET attempts=?", attempts); e != nil {
				t.Fatal(e)
			}
			if e = db.Close(); e != nil {
				t.Fatal(e)
			}
			reopened, e := spool.Open(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer reopened.Close()
			r.Local = reopened
			for range 25 {
				if e := r.Local.ClearHistoryRetry(t.Context(), "2026-12-02"); e != nil {
					t.Fatal(e)
				}
				p.fail = true
				_, _ = r.Step(t.Context(), "2026-12-04", "2026-12-01")
			}
			after, e := r.Local.ReadHistoryPart(t.Context(), "2026-12-02", 1)
			if e != nil || after.ID != before.ID || after.Announcement.Generation != before.Announcement.Generation || p.calls != 26 || p.reads != 1 {
				t.Fatalf("retry wedged/recreated: calls=%d reads=%d err=%v", p.calls, p.reads, e)
			}
			if e := r.Local.ClearHistoryRetry(t.Context(), "2026-12-02"); e != nil {
				t.Fatal(e)
			}
			if done, e := r.Step(t.Context(), "2026-12-04", "2026-12-01"); e != nil || !done {
				t.Fatal(done, e)
			}
			summary, e = reopened.SyncTelemetry(t.Context())
			if e != nil || len(summary.Failures) != 5 || len(summary.HistoryDays) != 1 || summary.HistoryDays[0].Result != "empty" {
				t.Fatalf("restart/loss %+v %v", summary, e)
			}
		})
	}
}

func TestInvalidColdReceiptRetainsRefusalReason(t *testing.T) {
	r, p, _ := fixture(t)
	p.receipt.State = "rejected"
	p.receipt.Reason = "invalid"
	if _, e := r.Step(t.Context(), "2026-12-04", "2026-12-01"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
}
