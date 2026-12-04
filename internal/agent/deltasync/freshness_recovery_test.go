package deltasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
)

func TestDataThroughRemainsFrozenAfterPartialFailureAndReceiptRecovery(t *testing.T) {
	for _, processed := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending_batch", true: "processed_checkpoint"}[processed], func(t *testing.T) {
			r, src, _ := runnerFixture(t)
			at := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
			r.Now = func() time.Time { return at }
			if e := r.Run(t.Context(), true, time.Minute); e != nil {
				t.Fatal(e)
			}
			baseline := at.Format(time.RFC3339)
			at = at.Add(time.Minute)
			for i := 1; i <= 1001; i++ {
				src.rows = append(src.rows, fixtureRow(i, src.day))
			}
			send := r.Send
			calls := 0
			r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
				calls++
				if calls == 2 {
					if processed {
						if _, e := send(ctx, id); e != nil {
							return spool.InlineRecord{}, e
						}
					}
					return spool.InlineRecord{}, errors.New("synthetic interruption after first accepted batch")
				}
				return send(ctx, id)
			}
			if e := r.Run(t.Context(), true, time.Minute); e == nil {
				t.Fatal("failure hidden")
			}
			s, e := r.Local.SyncTelemetry(t.Context())
			if e != nil || s.DataThrough != baseline || s.Cycles != "af" || s.ERPLastReadAt == baseline {
				t.Fatalf("partial failure %+v %v", s, e)
			}
			r.Send = send
			at = at.Add(time.Minute)
			if e = r.Run(t.Context(), true, time.Minute); e != nil {
				t.Fatal(e)
			}
			s, e = r.Local.SyncTelemetry(t.Context())
			if e != nil || s.DataThrough != at.Format(time.RFC3339) || s.Cycles != "afr" {
				t.Fatalf("completed delta after recovery stayed stale %+v %v", s, e)
			}
			at = at.Add(time.Minute)
			if e = r.Run(t.Context(), true, time.Minute); e != nil {
				t.Fatal(e)
			}
			s, e = r.Local.SyncTelemetry(t.Context())
			if e != nil || s.DataThrough != at.Format(time.RFC3339) || s.Cycles != "afra" {
				t.Fatalf("quiet convergence %+v %v", s, e)
			}
		})
	}
}
