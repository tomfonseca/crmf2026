package deltasync

import (
	"bytes"
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
)

type memorySource struct {
	day               string
	root              string
	rows              []rawsales.Row
	calls, deltaPages int
	starts            []source.HourCursor
}

func (s *memorySource) Clock(context.Context) (string, error) { s.calls++; return s.day, nil }
func (s *memorySource) sum(day string) source.DaySum {
	result := source.DaySum{Day: day}
	byHour := map[int][]rawsales.Row{}
	for _, r := range s.rows {
		if (*r.LocalTime)[:10] == day {
			h, _ := strconv.Atoi((*r.LocalTime)[11:13])
			byHour[h] = append(byHour[h], r)
		}
	}
	for h := 0; h < 24; h++ {
		if len(byHour[h]) > 0 {
			sum := rawsales.Sum(byHour[h])
			result.Hours = append(result.Hours, source.HourSum{Hour: h, Sum: sum})
			result.Total.Count += sum.Count
			result.Total.Sum += sum.Sum
			result.Total.Xor ^= sum.Xor
		}
	}
	return result
}
func (s *memorySource) delta(after int64, limit int) source.Delta {
	var result source.Delta
	for _, r := range s.rows {
		id, _ := strconv.ParseInt(*r.Movement, 10, 64)
		if id > after {
			if len(result.Rows) == limit {
				result.Truncated = true
				break
			}
			result.Rows = append(result.Rows, r)
			result.MaxID = max(result.MaxID, id)
		}
	}
	return result
}
func (s *memorySource) Cycle(_ context.Context, day string, after, overlap int64, limit int) (source.Cycle, error) {
	s.calls++
	var maxID int64
	for _, row := range s.rows {
		id, _ := strconv.ParseInt(*row.Movement, 10, 64)
		maxID = max(maxID, id)
	}
	return source.Cycle{MaxID: maxID, Delta: s.delta(max(after-overlap, 0), limit), Today: s.sum(day)}, nil
}
func (s *memorySource) Delta(_ context.Context, after int64, limit int) (source.Delta, error) {
	s.calls++
	s.deltaPages++
	return s.delta(after, limit), nil
}
func (s *memorySource) DaySums(_ context.Context, days []string) ([]source.DaySum, error) {
	s.calls++
	var result []source.DaySum
	for _, day := range days {
		result = append(result, s.sum(day))
	}
	return result, nil
}
func (s *memorySource) HourPage(_ context.Context, day string, hour int, after source.HourCursor, limit int) (source.HoursPage, error) {
	s.calls++
	s.starts = append(s.starts, after)
	result := source.HoursPage{Next: after}
	rows := append([]rawsales.Row(nil), s.rows...)
	sort.Slice(rows, func(i, j int) bool {
		a, b := *rows[i].LocalTime, *rows[j].LocalTime
		if a != b {
			return a < b
		}
		x, _ := strconv.Atoi(*rows[i].Movement)
		y, _ := strconv.Atoi(*rows[j].Movement)
		return x < y
	})
	for _, r := range rows {
		stamp := *r.LocalTime
		h, _ := strconv.Atoi(stamp[11:13])
		id, _ := strconv.ParseInt(*r.Movement, 10, 64)
		if stamp[:10] != day || h != hour || stamp < after.Time || (stamp == after.Time && id <= after.ID) {
			continue
		}
		if len(result.Rows) == limit {
			result.Truncated = true
			break
		}
		result.Rows = append(result.Rows, r)
		result.Next = source.HourCursor{Time: stamp, ID: id}
		result.MaxID = max(result.MaxID, id)
	}
	return result, nil
}
func runnerFixture(t *testing.T) (*Runner, *memorySource, map[string]rawsales.Row) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "spool")
	local, e := spool.Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = local.Close() })
	src := &memorySource{day: "2026-04-01", root: root}
	facts := map[string]rawsales.Row{}
	target := spool.TransferTarget{Origin: "https://fixture.invalid", Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}}
	r := &Runner{Local: local, Target: target, Source: src}
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		local := r.Local
		records, e := local.InlineTransfers(ctx)
		if e != nil {
			return spool.InlineRecord{}, e
		}
		var record spool.InlineRecord
		for _, item := range records {
			if item.LocalID == id {
				record = item
			}
		}
		record, e = local.UpdateInline(ctx, record, "pending", rawprotocol.Processing{})
		if e != nil {
			return record, e
		}
		_, data, e := local.ReadReady(ctx, id)
		if e != nil {
			return record, e
		}
		rows, e := parquet.Read[rawsales.Row](bytes.NewReader(data), int64(len(data)))
		if e != nil {
			return record, e
		}
		for _, row := range rows {
			facts[*row.Movement] = row
		}
		p := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: target.Identity, BatchID: uuid.New(), RequestID: record.RequestID, Announcement: record.Announcement, State: "raw_received", RawOnly: true, RawVerified: true}}
		return local.UpdateInline(ctx, record, "processed", p)
	}
	return r, src, facts
}
func run(t *testing.T, r *Runner) {
	t.Helper()
	if e := r.Run(t.Context(), true, time.Hour); e != nil {
		t.Fatal(e)
	}
}
func TestLargeHourContinuationAndNoPrematureConfirmation(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 2401; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	send := r.Send
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		st, _ := r.Local.SyncState(ctx)
		if st.Hours[src.day][10].Known {
			t.Fatal("hour confirmed before last receipt")
		}
		return send(ctx, id)
	}
	r.BatchLimit = 1
	run(t, r)
	st, _ := r.Local.SyncState(t.Context())
	// The delta baseline covers the snapshot; the independent hour is still partial.
	if st.Hours[src.day][10].Known || st.Watermark != 2401 {
		t.Fatal("partial hour checkpoint")
	}
	src.starts = nil
	r.BatchLimit = 20
	run(t, r)
	if len(src.starts) == 0 || src.starts[0].ID != 1000 {
		t.Fatal("interrupted hour did not continue from its confirmed cursor")
	}
	st, _ = r.Local.SyncState(t.Context())
	if !st.Hours[src.day][10].Known || st.Hours[src.day][10].Sum != rawsales.Sum(src.rows) || len(facts) != 2401 {
		t.Fatal("hour did not converge")
	}
	r.Send = send
	before, _ := r.Local.InlineTransfers(t.Context())
	run(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(after) != len(before) {
		t.Fatal("nothing new created a batch")
	}
	cancelled := "S"
	src.rows[0].Cancelled = &cancelled
	run(t, r)
	if *facts["1"].Cancelled != "S" {
		t.Fatal("correction missed")
	}
	src.rows = nil
	run(t, r)
	before, _ = r.Local.InlineTransfers(t.Context())
	run(t, r)
	after, _ = r.Local.InlineTransfers(t.Context())
	if len(after) != len(before) {
		t.Fatal("physical deletion loops")
	}
}
func TestDenseDeltaCursorAndRollover(t *testing.T) {
	r, src, facts := runnerFixture(t)
	run(t, r)
	src.day = "2026-04-02"
	run(t, r)
	for i := 1; i <= 2401; i++ {
		src.rows = append(src.rows, fixtureRow(i, "2026-04-01"))
	}
	run(t, r)
	if len(facts) != 2401 || src.deltaPages != 2 {
		t.Fatal("dense delta did not progress", len(facts), src.deltaPages)
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Watermark != 2401 {
		t.Fatal("watermark not advanced")
	}
	// Even an explicitly configured overlap filling the entire first page must
	// not pin subsequent pages to the confirmed watermark.
	r.Overlap = 1000
	for i := 2402; i <= 3402; i++ {
		src.rows = append(src.rows, fixtureRow(i, "2026-04-01"))
	}
	beforePages := src.deltaPages
	run(t, r)
	current, _ := r.Local.SyncState(t.Context())
	if len(facts) != 3402 || current.Watermark != 3402 || src.deltaPages-beforePages != 2 {
		t.Fatal("overlap pinned read cursor")
	}
	src.day = "2026-04-03"
	value := "S"
	src.rows[0].Cancelled = &value
	run(t, r)
	// Only D-1 is reconciled on rollover; older repair belongs to E14/E15.
	if st.Day != "2026-04-02" {
		t.Fatal("rollover marker")
	}
}
func TestGatePendingInspectionAndSingleFlight(t *testing.T) {
	r, src, _ := runnerFixture(t)
	if e := r.Run(t.Context(), false, time.Minute); e != nil || src.calls != 0 {
		t.Fatal("gate read ERP", e)
	}
	src.rows = []rawsales.Row{fixtureRow(1, src.day)}
	send := r.Send
	r.Send = func(context.Context, string) (spool.InlineRecord, error) {
		return spool.InlineRecord{}, context.Canceled
	}
	if r.Run(t.Context(), true, time.Minute) == nil {
		t.Fatal("uncertain pending not preserved")
	}
	calls := src.calls
	resumed := false
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		if !resumed {
			if src.calls != calls {
				t.Fatal("ERP read before pending was resumed")
			}
			resumed = true
		}
		return send(ctx, id)
	}
	run(t, r)
	r.Send = send
	if !resumed || src.calls <= calls {
		t.Fatal("did not continue after pending")
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := r.Run(t.Context(), true, time.Minute); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	records, _ := r.Local.InlineTransfers(t.Context())
	if len(records) != 1 {
		t.Fatal("single flight duplicated batch")
	}
	// Prepare a second pending lot, then exhaust its durable retry budget.
	src.rows = append(src.rows, fixtureRow(2, src.day))
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		records, _ := r.Local.InlineTransfers(ctx)
		for _, item := range records {
			if item.LocalID == id {
				return r.Local.UpdateInline(ctx, item, "inspection", rawprotocol.Processing{})
			}
		}
		return spool.InlineRecord{}, ErrBlocked
	}
	if r.Run(t.Context(), true, time.Minute) == nil {
		t.Fatal("inspection ignored")
	}
	calls = src.calls
	if e := r.Run(t.Context(), true, time.Minute); e != ErrBlocked || src.calls != calls {
		t.Fatal("inspection did not block before ERP", e)
	}
}
