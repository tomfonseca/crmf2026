package deltasync

import (
	"context"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
)

func TestRolloverRepairsPreviousDayExactlyOnce(t *testing.T) {
	r, src, facts := runnerFixture(t)
	old := src.day
	src.rows = append(src.rows, fixtureRow(1, old))
	run(t, r)
	cancelled := "S"
	src.rows[0].Cancelled = &cancelled
	src.day = "2026-04-02"
	run(t, r)
	if *facts["1"].Cancelled != "S" {
		t.Fatal("D-1 correction missed")
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Day != src.day || !st.Hours[old][10].Known {
		t.Fatal("rollover checkpoint")
	}
	before, _ := r.Local.InlineTransfers(t.Context())
	run(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(before) != len(after) {
		t.Fatal("D-1 repair repeated")
	}
}
func TestHalfIntervalPreservesPendingAndResumes(t *testing.T) {
	r, src, facts := runnerFixture(t)
	src.rows = append(src.rows, fixtureRow(1, src.day))
	send := r.Send
	r.Send = func(ctx context.Context, _ string) (spool.InlineRecord, error) {
		<-ctx.Done()
		return spool.InlineRecord{}, ctx.Err()
	}
	start := time.Now()
	if e := r.Run(t.Context(), true, 100*time.Millisecond); e != nil {
		t.Fatal(e)
	}
	if time.Since(start) > time.Second {
		t.Fatal("cycle ignored half-interval ceiling")
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Watermark != 0 || st.Hours[src.day][10].Known {
		t.Fatal("deadline advanced checkpoint")
	}
	r.Send = send
	run(t, r)
	if len(facts) != 1 {
		t.Fatal("pending did not converge")
	}
}

type changingHour struct {
	*memorySource
	changed bool
}

func (s *changingHour) HourPage(ctx context.Context, day string, hour int, after source.HourCursor, limit int) (source.HoursPage, error) {
	page, e := s.memorySource.HourPage(ctx, day, hour, after, limit)
	if !s.changed && page.Truncated {
		value := "S"
		s.rows[len(s.rows)-1].Cancelled = &value
		s.changed = true
	}
	return page, e
}
func TestMixedHourSnapshotsDoNotConfirmUnsentChecksum(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 1001; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	r.Source = &changingHour{memorySource: src}
	run(t, r)
	st, _ := r.Local.SyncState(t.Context())
	if st.Hours[src.day][10].Known {
		t.Fatal("mixed snapshots marked confirmed")
	}
	run(t, r)
	st, _ = r.Local.SyncState(t.Context())
	if !st.Hours[src.day][10].Known || len(facts) != 1001 {
		t.Fatal("stable restart did not converge")
	}
}
func TestHardBatchCeiling(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 20001; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	r.BatchLimit = 999
	run(t, r)
	records, _ := r.Local.InlineTransfers(t.Context())
	st, _ := r.Local.SyncState(t.Context())
	if len(records) != MaxBatches || len(facts) != 20000 || st.Hours[src.day][10].Known {
		t.Fatal("hard batch ceiling ignored")
	}
}
