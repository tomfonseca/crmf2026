package deltasync

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

var ErrBlocked = errors.New("delta synchronization blocked; inspect local queue/status")

// Source preserves the real SELECT-only source operations behind a test seam.
type Source interface {
	Clock(context.Context) (string, error)
	Cycle(context.Context, string, int64, int64, int) (source.Cycle, error)
	Delta(context.Context, int64, int) (source.Delta, error)
	DaySums(context.Context, []string) ([]source.DaySum, error)
	HourPage(context.Context, string, int, source.HourCursor, int) (source.HoursPage, error)
}
type Runner struct {
	mu      sync.Mutex
	Local   *spool.Store
	Target  spool.TransferTarget
	Source  Source
	Send    func(context.Context, string) (spool.InlineRecord, error)
	Overlap int64
	// BatchLimit can lower (never increase) the hard limit for diagnostics/tests.
	BatchLimit int
}

func (r *Runner) Run(ctx context.Context, authorized bool, interval time.Duration) (err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !authorized {
		return nil
	} // No ERP calls, even for clock sampling.
	if r.Local == nil || r.Source == nil || r.Send == nil || r.Overlap < 0 || interval <= 0 {
		return ErrPlan
	}
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, interval/2)
	defer cancel()
	defer func() {
		if ctx.Err() != nil && outer.Err() == nil {
			err = nil
		}
	}()
	limit := r.BatchLimit
	if limit <= 0 || limit > MaxBatches {
		limit = MaxBatches
	}
	sent := 0
	report, e := r.Local.Inspect(ctx)
	if e != nil {
		return e
	}
	inline := map[string]bool{}
	for _, record := range report.Inline {
		inline[record.LocalID] = true
		if record.Target != r.Target || record.InlineState == "inspection" {
			return ErrBlocked
		}
	}
	for _, lot := range report.Lots {
		if lot.State == "abandoned" {
			continue
		}
		if lot.State != "ready" {
			return ErrBlocked
		}
		if !inline[lot.ID] {
			complete := false
			for _, t := range report.Transfers {
				if t.LocalID == lot.ID && t.State == "raw_received" {
					complete = true
				}
			}
			if !complete {
				return ErrBlocked
			}
		}
	}
	if e = r.Local.EnableSync(ctx, r.Target); e != nil {
		return e
	}
	// Recover every checkpoint before capturing another source snapshot.
	for _, record := range report.Inline {
		if record.InlineState == "pending" {
			if sent >= limit {
				return nil
			}
			sent++
			record, e = r.Send(ctx, record.LocalID)
			if e != nil {
				return e
			}
		}
		if record.InlineState != "processed" {
			return ErrBlocked
		}
		if e = r.Local.ConfirmSync(ctx, record.LocalID); e != nil {
			return e
		}
	}
	if e = r.Local.PruneSync(ctx, time.Now()); e != nil {
		return e
	}
	if sent >= limit {
		return nil
	}
	st, e := r.Local.SyncState(ctx)
	if e != nil {
		return e
	}
	day, e := r.Source.Clock(ctx)
	if e != nil {
		return e
	}
	if PreviousDay(day) == "" {
		return ErrPlan
	}
	cycle, e := r.Source.Cycle(ctx, day, st.Watermark, r.Overlap, 1000)
	if e != nil {
		return e
	}
	first := st.StartDay == ""
	if first {
		if e = r.Local.SaveSyncObservation(ctx, day, nil); e != nil {
			return e
		}
		st, e = r.Local.SyncState(ctx)
		if e != nil {
			return e
		}
	}
	seen := map[string]bool{}
	sendRows := func(rows []rawsales.Row, patch spool.SyncPatch) (bool, error) {
		batches, e := Plan(rows)
		if e != nil {
			return false, e
		}
		for i, b := range batches {
			if sent >= limit || ctx.Err() != nil {
				return false, ctx.Err()
			}
			lot, e := r.Local.Begin(ctx, b.Day)
			if e != nil {
				return false, e
			}
			for start := 0; start < len(b.Rows); start += 200 {
				if e = lot.Append(ctx, b.Rows[start:min(start+200, len(b.Rows))]); e != nil {
					_ = lot.Stop()
					return false, e
				}
			}
			receipt, e := lot.Seal(ctx)
			if e != nil {
				return false, e
			}
			if receipt.Bytes > MaxInlineBytes {
				return false, ErrPlan
			}
			a := batchmeta.Announcement{Version: 2, Stream: "sales_items", Track: "hot", SHA256: receipt.SHA256, Size: receipt.Bytes, RowCount: receipt.Rows, WindowFrom: b.Day, WindowTo: b.Day, ConnectorVersion: "linxbig-sold-map-v1", Mode: "delta", WatermarkFrom: b.From, WatermarkTo: b.To}
			record, e := r.Local.PrepareInline(ctx, receipt.ID, r.Target, a, 5)
			if e != nil {
				return false, e
			}
			p := spool.SyncPatch{}
			if i == len(batches)-1 {
				p = patch
			}
			if e = r.Local.StageSync(ctx, record.LocalID, p); e != nil {
				return false, e
			}
			sent++
			record, e = r.Send(ctx, record.LocalID)
			if e != nil {
				return false, e
			}
			if record.InlineState != "processed" {
				return false, ErrBlocked
			}
			if e = r.Local.ConfirmSync(ctx, record.LocalID); e != nil {
				return false, e
			}
			for _, row := range b.Rows {
				seen[*row.Movement] = true
			}
		}
		return true, nil
	}
	reconcile := func(sum source.DaySum) (bool, error) {
		current, e := r.Local.SyncState(ctx)
		if e != nil {
			return false, e
		}
		var expected [24]rawsales.Checksum
		for _, h := range sum.Hours {
			expected[h.Hour] = h.Sum
		}
		for _, hour := range ChangedHours(current, sum) {
			cursor := source.HourCursor{}
			var accumulated rawsales.Checksum
			for {
				if sent >= limit || ctx.Err() != nil {
					return false, ctx.Err()
				}
				page, e := r.Source.HourPage(ctx, sum.Day, hour, cursor, 1000)
				if e != nil {
					return false, e
				}
				add := rawsales.Sum(page.Rows)
				accumulated.Count += add.Count
				accumulated.Sum += add.Sum
				accumulated.Xor ^= add.Xor
				patch := spool.SyncPatch{}
				// Mixed source snapshots cannot confirm a checksum they did not send.
				final := !page.Truncated && accumulated == expected[hour]
				if final {
					patch = spool.SyncPatch{Day: sum.Day, Hour: &hour, Sum: expected[hour]}
				}
				if len(page.Rows) > 0 {
					done, e := sendRows(page.Rows, patch)
					if e != nil || !done {
						return false, e
					}
				} else if final && accumulated.Count == 0 {
					// No central deletion is claimed: remember the observed empty hour only.
					if e = r.Local.SaveSyncObservation(ctx, sum.Day, &hour); e != nil {
						return false, e
					}
				}
				if !page.Truncated {
					if !final {
						return false, nil
					}
					break
				}
				if page.Next == cursor || len(page.Rows) == 0 {
					return false, ErrPlan
				}
				cursor = page.Next
			}
		}
		return true, nil
	}
	if st.Day != day && !first {
		sums, e := r.Source.DaySums(ctx, []string{PreviousDay(day)})
		if e != nil {
			return e
		}
		if len(sums) != 1 {
			return ErrPlan
		}
		done, e := reconcile(sums[0])
		if e != nil || !done {
			return e
		}
		if e = r.Local.SaveSyncObservation(ctx, day, nil); e != nil {
			return e
		}
	}
	done, e := reconcile(cycle.Today)
	if e != nil || !done {
		return e
	}
	if first {
		return nil
	} // Earlier history belongs to backfill, not bootstrap.
	page := cycle.Delta
	cursor := max(st.Watermark-r.Overlap, int64(0))
	for {
		var rows []rawsales.Row
		for _, row := range page.Rows {
			if row.LocalTime == nil || row.Movement == nil {
				return ErrPlan
			}
			rowDay := (*row.LocalTime)[:10]
			if !seen[*row.Movement] && rowDay >= st.StartDay && rowDay <= day {
				rows = append(rows, row)
			}
		}
		done, e := sendRows(rows, spool.SyncPatch{})
		if e != nil || !done {
			return e
		}
		if !page.Truncated || sent >= limit {
			return nil
		}
		if page.MaxID <= cursor {
			return ErrPlan
		}
		cursor = page.MaxID
		page, e = r.Source.Delta(ctx, cursor, 1000)
		if e != nil {
			return e
		}
	}
}
