package deltasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
)

func TestDeadlineAfterLocalCommitResumesOriginalPendingRequest(t *testing.T) {
	r, src, _ := runnerFixture(t)
	run(t, r)
	src.rows = append(src.rows, fixtureRow(1, src.day))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	send := r.Send
	var id string
	r.Send = func(ctx context.Context, localID string) (spool.InlineRecord, error) {
		id = localID
		cancel()
		return spool.InlineRecord{}, ctx.Err()
	}
	if e := r.Run(ctx, true, time.Hour); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	before, e := r.Local.InlineTransfers(t.Context())
	if e != nil || len(before) != 1 || before[0].LocalID != id || before[0].InlineState != "pending" {
		t.Fatal(before, e)
	}
	state, e := r.Local.SyncState(t.Context())
	if e != nil || state.Watermark != 0 {
		t.Fatal("premature checkpoint", state, e)
	}
	recovered := false
	r.Send = func(ctx context.Context, localID string) (spool.InlineRecord, error) {
		if !recovered {
			records, e := r.Local.InlineTransfers(ctx)
			if e != nil || localID != id || len(records) != 1 || records[0].RequestID != before[0].RequestID {
				t.Fatal("replaced canceled request", records, e)
			}
			recovered = true
		}
		return send(ctx, localID)
	}
	run(t, r)
	if !recovered {
		t.Fatal("pending request not recovered")
	}
}
