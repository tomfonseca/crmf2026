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
func TestCallerCancellationPreservesPendingAndResumes(t *testing.T) {
	r, src, facts := runnerFixture(t)
	src.rows = append(src.rows, fixtureRow(1, src.day))
	send := r.Send
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.Send = func(ctx context.Context, _ string) (spool.InlineRecord, error) {
		cancel()
		<-ctx.Done()
		return spool.InlineRecord{}, ctx.Err()
	}
	if e := r.Run(ctx, true, time.Minute); e != context.Canceled {
		t.Fatal(e)
	}
	records, _ := r.Local.InlineTransfers(t.Context())
	if len(records) != 1 || records[0].InlineState != "pending" {
		t.Fatal("cancelled send did not preserve pending")
	}
	st, _ := r.Local.SyncState(t.Context())
	// The source baseline is durable, but no hour/receipt was confirmed.
	if st.Watermark != 1 || st.Hours[src.day][10].Known || st.Pass == nil || st.Pass.ID != 0 {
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
		s.rows[0].Cancelled = &value
		s.changed = true
	}
	return page, e
}
func TestHourConfirmsInitialReferenceThenRepairsChangedPrefix(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 1001; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	initial := src.sum(src.day).Hours[0].Sum
	r.Source = &changingHour{memorySource: src}
	run(t, r)
	st, _ := r.Local.SyncState(t.Context())
	if !st.Hours[src.day][10].Known || st.Hours[src.day][10].Sum != initial || *facts["1"].Cancelled != "N" {
		t.Fatal("pass did not retain its initial reference")
	}
	run(t, r)
	st, _ = r.Local.SyncState(t.Context())
	if !st.Hours[src.day][10].Known || st.Hours[src.day][10].Sum == initial || len(facts) != 1001 || *facts["1"].Cancelled != "S" {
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
