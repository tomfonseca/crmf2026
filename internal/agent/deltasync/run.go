package deltasync

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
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
	// Timezone resolves hourly check metadata using the existing pinned rules.
	Timezone string
	// SpoolVolume is a known drive unit only, never a directory or UNC path.
	SpoolVolume string
	// Now is an optional cycle timing/observation clock, not an ERP date source.
	Now func() time.Time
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
	now := r.Now
	if now == nil {
		now = time.Now
	}
	started := now()
	if e := r.Local.EnableSync(ctx, r.Target); e != nil {
		return e
	}
	summary := agentcontrol.SyncTelemetry{IntervalSeconds: int(interval / time.Second), Mode: "idle", SpoolVolume: r.SpoolVolume}
	if previous, e := r.Local.SyncTelemetry(ctx); e == nil && previous != nil {
		summary.ERPLastReadAt = previous.ERPLastReadAt
		summary.HourCheck = previous.HourCheck
	}
	observed := &observedSource{Source: r.Source, now: now, summary: &summary}
	original := r.Source
	r.Source = observed
	defer func() { r.Source = original }()
	applied, repeated, repair, complete := false, false, false, false
	deltaThrough := ""
	defer func() {
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		finished := now()
		ended := finished.UTC()
		ms := max(int64(0), finished.Sub(started).Milliseconds())
		summary.LastCycleAt = ended.Format(time.RFC3339)
		summary.LastCycleMS = &ms
		summary.NextCycleAt = ended.Add(interval).Format(time.RFC3339)
		outcome := byte('a')
		if applied {
			summary.Mode = "delta"
			outcome = 'p'
		}
		if repair {
			summary.Mode = "repair"
			repeated = true
		}
		if repeated || !complete {
			outcome = 'r'
		}
		if err != nil {
			summary.Mode = "blocked"
			outcome = 'f'
		}
		if err == nil {
			summary.DataThrough = deltaThrough
		}
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if e := r.Local.SaveSyncTelemetry(saveCtx, summary, outcome); e != nil && err == nil {
			err = e
		}
	}()
	deadline := started.Add(interval / 2)
	// The cycle budget is a soft admission ceiling, never cancellation of the
	// first batch. Caller/service cancellation still bounds every operation.
	limit := r.BatchLimit
	if limit <= 0 || limit > MaxBatches {
		limit = MaxBatches
	}
	sent, emptyPages := 0, 0
	canStart := func() bool {
		ok := sent < limit && (sent == 0 && emptyPages == 0 || now().Before(deadline))
		if !ok {
			repeated = true
		}
		return ok
	}
	recovering, e := r.Local.SyncNeedsRecovery(ctx)
	if e != nil {
		return e
	}
	repeated = recovering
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
	// Recover every checkpoint before capturing another source snapshot.
	for _, record := range report.Inline {
		if record.InlineState == "pending" {
			repeated = true
			if !canStart() {
				return nil
			}
			sent++
			record, e = r.Send(ctx, record.LocalID)
			if e != nil {
				return e
			}
			applied = true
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
	if !canStart() {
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
	initializing := !st.DeltaInitialized
	resetDelta := initializing && st.Watermark == 0
	if initializing {
		baseline := st.Watermark
		// Preserve existing confirmed cursors; only legacy zero needs a baseline.
		if resetDelta {
			baseline = max(cycle.MaxID, cycle.Delta.MaxID)
		}
		if e = r.Local.SaveSyncCursor(ctx, day, baseline, true); e != nil {
			return e
		}
		st, e = r.Local.SyncState(ctx)
		if e != nil {
			return e
		}
	}
	seen := map[string]bool{}
	sendRows := func(rows []rawsales.Row, patch spool.SyncPatch) (bool, error) {
		batches, e := plan(rows, patch.Pass != nil || len(patch.Hours) > 0)
		if e != nil {
			return false, e
		}
		if len(patch.Hours) > 0 && len(batches) != 1 {
			return false, ErrPlan
		}
		for i, b := range batches {
			if st.ColdDays[b.Day] {
				return false, ErrPlan
			}
			if !canStart() || ctx.Err() != nil {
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
			p := spool.SyncPatch{}
			if patch.Pass != nil {
				next := *patch.Pass
				last := b.Rows[len(b.Rows)-1]
				next.Time = *last.LocalTime
				next.ID, _ = strconv.ParseInt(*last.Movement, 10, 64)
				p = spool.SyncPatch{Pass: &next, Finish: patch.Finish && i == len(batches)-1}
			} else if i == len(batches)-1 {
				p = patch
			}
			record, e := r.Local.PrepareSyncInline(ctx, receipt.ID, r.Target, a, p)
			if e != nil {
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
			applied = true
			if record.Attempts > 1 {
				repeated = true
			}
			for _, row := range b.Rows {
				seen[*row.Movement] = true
			}
		}
		return true, nil
	}
	type hourKey struct {
		day  string
		hour int
	}
	completed := map[hourKey]bool{}
	resumePass := func(pass spool.HourPass) (bool, error) {
		if st.ColdDays[pass.Day] {
			return false, ErrPlan
		}
		if st.StartDay != "" && !first && pass.Reference.Count > 0 {
			repair = true
		}
		setHourCheck(&summary, r.Timezone, pass.Day, pass.Hour, "repairing")
		cursor := source.HourCursor{Time: pass.Time, ID: pass.ID}
		for {
			if !canStart() || ctx.Err() != nil {
				return false, ctx.Err()
			}
			page, e := r.Source.HourPage(ctx, pass.Day, pass.Hour, cursor, 1000)
			if e != nil {
				return false, e
			}
			if len(page.Rows) == 0 {
				if page.Truncated {
					return false, ErrPlan
				}
				if e = r.Local.FinishEmptySyncHour(ctx, pass); e != nil {
					return false, e
				}
				emptyPages++
				completed[hourKey{pass.Day, pass.Hour}] = true
				return true, nil
			}
			if page.Next == cursor {
				return false, ErrPlan
			}
			done, e := sendRows(page.Rows, spool.SyncPatch{Pass: &pass, Finish: !page.Truncated})
			if e != nil || !done {
				return false, e
			}
			if !page.Truncated {
				completed[hourKey{pass.Day, pass.Hour}] = true
				return true, nil
			}
			// Read back the atomically receipt-confirmed cursor, never the lookahead.
			state, e := r.Local.SyncState(ctx)
			if e != nil || state.Pass == nil {
				return false, ErrPlan
			}
			pass = *state.Pass
			cursor = source.HourCursor{Time: pass.Time, ID: pass.ID}
		}
	}
	readDelta := func() error {
		if first || resetDelta {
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
				if !seen[*row.Movement] && !st.ColdDays[rowDay] && rowDay >= st.StartDay && rowDay <= day {
					rows = append(rows, row)
				}
			}
			done, e := sendRows(rows, spool.SyncPatch{})
			if e != nil || !done {
				return e
			}
			if len(rows) == 0 && page.Truncated {
				emptyPages++
			}
			if e = r.Local.SaveSyncCursor(ctx, day, page.MaxID, false); e != nil {
				return e
			}
			if !page.Truncated {
				deltaThrough = observed.readAt
				return nil
			}
			if !canStart() {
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
	if e = readDelta(); e != nil {
		return e
	}
	if !first && !resetDelta && deltaThrough == "" {
		return nil
	}
	// Resume legacy 0.4.0 passes without replacing their reference or cursor.
	if st.Pass != nil {
		repeated = true
		done, e := resumePass(*st.Pass)
		if e != nil || !done {
			return e
		}
		if !canStart() {
			return nil
		}
	}
	reconcile := func(sum source.DaySum) (bool, error) {
		if st.ColdDays[sum.Day] {
			return false, ErrPlan
		}
		setHourCheck(&summary, r.Timezone, sum.Day, 23, "pending")
		current, e := r.Local.SyncState(ctx)
		if e != nil {
			return false, e
		}
		var expected [24]rawsales.Checksum
		for _, h := range sum.Hours {
			if h.Hour < 0 || h.Hour > 23 {
				return false, ErrPlan
			}
			expected[h.Hour] = h.Sum
		}
		var grouped []rawsales.Row
		var checkpoints []spool.HourCheckpoint
		flush := func() (bool, error) {
			if len(grouped) == 0 {
				return true, nil
			}
			done, err := sendRows(grouped, spool.SyncPatch{Day: sum.Day, Hours: checkpoints})
			if done && err == nil {
				for _, h := range checkpoints {
					completed[hourKey{sum.Day, h.Hour}] = true
				}
				grouped, checkpoints = nil, nil
			}
			return done, err
		}
		for _, hour := range ChangedHours(current, sum) {
			if completed[hourKey{sum.Day, hour}] {
				continue
			}
			if !canStart() || ctx.Err() != nil {
				return false, ctx.Err()
			}
			if expected[hour].Count > 0 && !first {
				repair = true
			}
			// Only whole bounded hours are coalesced. Large/byte-split hours retain
			// the legacy receipt-confirmed durable cursor, including after upgrade.
			if !first && expected[hour].Count > 0 && expected[hour].Count <= rawsales.MaxRows {
				page, err := r.Source.HourPage(ctx, sum.Day, hour, source.HourCursor{}, rawsales.MaxRows)
				if err != nil {
					return false, err
				}
				if !page.Truncated && len(page.Rows) > 0 {
					candidate := append(append([]rawsales.Row(nil), grouped...), page.Rows...)
					size, err := EncodedSize(candidate)
					if err != nil {
						return false, err
					}
					if len(candidate) > rawsales.MaxRows || size > MaxInlineBytes {
						if done, err := flush(); err != nil || !done {
							return false, err
						}
						candidate = page.Rows
						size, err = EncodedSize(candidate)
						if err != nil {
							return false, err
						}
					}
					if size <= MaxInlineBytes {
						grouped = candidate
						checkpoints = append(checkpoints, spool.HourCheckpoint{Hour: hour, Sum: expected[hour]})
						continue
					}
				}
			}
			if done, err := flush(); err != nil || !done {
				return false, err
			}
			pass, e := r.Local.BeginSyncHour(ctx, spool.HourPass{Day: sum.Day, Hour: hour, Reference: expected[hour]})
			if e != nil {
				return false, e
			}
			done, e := resumePass(pass)
			if e != nil || !done {
				return false, e
			}
		}
		if done, err := flush(); err != nil || !done {
			return false, err
		}
		for hour, verify := range st.Verify[sum.Day] {
			if verify && !completed[hourKey{sum.Day, hour}] {
				if e = r.Local.AcknowledgeSyncHour(ctx, sum.Day, hour, expected[hour]); e != nil {
					return false, e
				}
			}
		}
		setHourCheck(&summary, r.Timezone, sum.Day, 23, "ok")
		return true, nil
	}
	// A completed pass needs a later snapshot even if its day is no longer
	// D0/D-1. Otherwise a midnight rollover could hide a changed sent prefix.
	var verifyDays []string
	for verifyDay, flags := range st.Verify {
		if flags != ([24]bool{}) && st.ColdDays[verifyDay] {
			return ErrPlan
		}
		if flags != ([24]bool{}) && verifyDay != day && (st.Day == day || verifyDay != PreviousDay(day)) {
			verifyDays = append(verifyDays, verifyDay)
		}
	}
	sort.Strings(verifyDays)
	for _, verifyDay := range verifyDays {
		sums, e := r.Source.DaySums(ctx, []string{verifyDay})
		if e != nil {
			return e
		}
		if len(sums) != 1 || sums[0].Day != verifyDay {
			return ErrPlan
		}
		done, e := reconcile(sums[0])
		if e != nil || !done {
			return e
		}
		if !canStart() {
			return nil
		}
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
		if e = r.Local.MarkPreviousReady(ctx); e != nil {
			return e
		}
	}
	done, e := reconcile(cycle.Today)
	if e != nil || !done {
		return e
	}
	if !first && st.Day == day && !st.PreviousReady {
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
		if e = r.Local.MarkPreviousReady(ctx); e != nil {
			return e
		}
	}
	complete = true
	if first || resetDelta {
		deltaThrough = observed.readAt
	}
	return nil
}
