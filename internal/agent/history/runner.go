package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

var ErrCold = errors.New("cold operation unconfirmed")
var ErrDayHot = errors.New("cold day still hot")
var ErrChecksum = errors.New("cold day checksum mismatch")
var ErrInvalid = errors.New("cold generation rejected invalid")

type RefusalError struct{ Validation *rawsales.ValidationIssue }

func (e *RefusalError) Error() string { return ErrInvalid.Error() }
func (e *RefusalError) Unwrap() error { return ErrInvalid }

type Sender interface {
	ColdPart(context.Context, string, uuid.UUID, batchmeta.Announcement, []byte) error
	ColdStatus(context.Context, string, string, string) (deviceclient.ColdReceipt, error)
}
type Runner struct {
	Local   *spool.Store
	Target  spool.TransferTarget
	Sender  Sender
	Token   string
	Version string
	// Capture checks the hot frontier under the shared ERP gate before invoking read.
	Capture func(context.Context, string, func([]rawsales.Row) error) (bool, error)
}

// Next never forgets confirmed days when the plan shrinks. Started generations
// outside the new target are paused intact, and resume if the plan expands.
func Next(today, from string, days []spool.HistoryDay) (string, error) {
	d, e := time.Parse(time.DateOnly, today)
	f, fe := time.Parse(time.DateOnly, from)
	if e != nil || fe != nil || d.Format(time.DateOnly) != today || f.Format(time.DateOnly) != from || f.Year() < 2000 || d.Year() > 2100 {
		return "", ErrCold
	}
	done := map[string]bool{}
	for _, day := range days {
		done[day.Day] = day.State == "confirmed" || day.State == "failed" || day.NextAttempt > time.Now().UTC().Unix()
	}
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	if f.After(first) {
		f = first
	}
	for x := d.AddDate(0, 0, -2); !x.Before(f); x = x.AddDate(0, 0, -1) {
		day := x.Format(time.DateOnly)
		if !done[day] {
			return day, nil
		}
	}
	return "", nil
}

func encode(rows []rawsales.Row) ([]byte, error) {
	var b bytes.Buffer
	w := parquet.NewGenericWriter[rawsales.Row](&b, parquet.Compression(&zstd.Codec{}), parquet.MaxRowsPerRowGroup(200), parquet.KeyValueMetadata("crmf.local.format", rawsales.Format))
	for start := 0; start < len(rows); start += 200 {
		if _, e := w.Write(rows[start:min(start+200, len(rows))]); e != nil {
			return nil, e
		}
		if e := w.Flush(); e != nil {
			return nil, e
		}
	}
	if e := w.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func (r *Runner) Step(ctx context.Context, today, from string) (done bool, err error) {
	if r.Local == nil || r.Sender == nil || r.Capture == nil {
		return false, ErrCold
	}
	if e := r.Local.EnableHistory(ctx, r.Target); e != nil {
		return false, e
	}
	if e := r.Local.RetryHistoryVersion(ctx, r.Version); e != nil {
		return false, e
	}
	days, e := r.Local.HistoryDays(ctx)
	if e != nil {
		return false, e
	}
	day, e := Next(today, from, days)
	if e != nil || day == "" {
		return false, e
	}
	defer func() {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if err != nil || !done {
			reason := deviceclient.FailureReason(err)
			if errors.Is(err, ErrInvalid) {
				reason = "invalid"
				var refusal *RefusalError
				if errors.As(err, &refusal) && refusal.Validation != nil {
					if b, e := json.Marshal(refusal.Validation); e == nil {
						reason = string(b)
					}
				}
			}
			if e := r.Local.DeferHistory(saveCtx, day, reason, r.Version, errors.Is(err, ErrInvalid)); e != nil {
				err = e
			}
		} else if e := r.Local.ClearHistoryRetry(saveCtx, day); e != nil {
			err = e
		}
		at := time.Now().UTC().Format(time.RFC3339)
		result := "pending"
		rows := int64(0)
		if p, e := r.Local.ReadHistoryPart(saveCtx, day, 1); e == nil {
			rows = p.Announcement.DayRows
		}
		if done {
			result = "applied"
			if rows == 0 {
				result = "empty"
			}
		}
		if err != nil {
			result = "failed"
		}
		_ = r.Local.RecordHistoryDay(saveCtx, agentcontrol.SyncDay{Day: day, Result: result, Rows: rows, At: at})
		if err != nil {
			stage, reason := "cold_send", deviceclient.FailureReason(err)
			switch {
			case errors.Is(err, ErrDayHot):
				stage, reason = "cold_receipt", "day_still_hot"
			case errors.Is(err, ErrChecksum):
				stage, reason = "cold_receipt", "checksum_mismatch"
			case errors.Is(err, ErrInvalid):
				stage, reason = "cold_receipt", "invalid"
			case errors.Is(err, source.ErrCapture), errors.Is(err, source.ErrConnection):
				stage, reason = "cold_read", "local_state"
			case errors.Is(err, spool.ErrState), errors.Is(err, spool.ErrLimit):
				stage, reason = "cold_spool", "local_state"
			}
			_ = r.Local.RecordSyncFailure(saveCtx, agentcontrol.SyncFailure{At: at, Track: "cold", Stage: stage, Reason: reason, Day: day})
		}
	}()
	state := spool.HistoryDay{Day: day, State: "reading"}
	for _, d := range days {
		if d.Day == day {
			state = d
		}
	}
	if state.State == "reading" {
		generation, e := r.Local.BeginHistory(ctx, day)
		if e != nil {
			return false, e
		}
		n := 0
		sum := batchmeta.DayChecksum{}
		var appendRows func([]rawsales.Row) error
		appendRows = func(rows []rawsales.Row) error {
			body, e := encode(rows)
			if e != nil {
				return e
			}
			if len(body) > deviceclient.MaxInlineBytes || len(rows) > 5000 {
				if len(rows) < 2 {
					return ErrCold
				}
				mid := len(rows) / 2
				if e = appendRows(rows[:mid]); e != nil {
					return e
				}
				return appendRows(rows[mid:])
			}
			n++
			hash := sha256.Sum256(body)
			a := batchmeta.Announcement{Version: 3, Stream: "sales_items", Track: "cold", Mode: "snapshot", WindowFrom: day, WindowTo: day, Generation: generation, Part: n, ConnectorVersion: "linxbig-sold-map-v1", RowCount: int64(len(rows)), Size: int64(len(body)), SHA256: hex.EncodeToString(hash[:])}
			s := rawsales.Sum(rows)
			sum.Count += s.Count
			sum.Sum += s.Sum
			sum.Xor ^= s.Xor
			return r.Local.AppendHistory(ctx, day, n, a, body)
		}
		ready, e := r.Capture(ctx, day, appendRows)
		if e != nil || !ready {
			return false, e
		}
		if n == 0 {
			if e = appendRows(nil); e != nil {
				return false, e
			}
		}
		if e = r.Local.SealHistory(ctx, day, n, sum); e != nil {
			return false, e
		}
		state.Generation = generation
		state.State = "pending"
	}
	if state.State == "pending" {
		parts := 1
		for part := 1; part <= parts; part++ {
			p, e := r.Local.ReadHistoryPart(ctx, day, part)
			if e != nil {
				return false, e
			}
			if p.Announcement.Generation != state.Generation || part > 1 && parts != p.Announcement.Parts {
				return false, ErrCold
			}
			parts = p.Announcement.Parts
			if p.Received {
				continue
			}
			if e = r.Local.AttemptHistory(ctx, day, p.Announcement.Part); e != nil {
				return false, e
			}
			if e = r.Sender.ColdPart(ctx, r.Token, p.ID, p.Announcement, p.Body); e != nil {
				return false, e
			}
			if e = r.Local.ReceiveHistory(ctx, day, p.Announcement.Part); e != nil {
				return false, e
			}
		}
		if e = r.Local.SetHistoryState(ctx, day, "sent"); e != nil {
			return false, e
		}
	}
	receipt, e := r.Sender.ColdStatus(ctx, r.Token, day, state.Generation)
	if e != nil {
		return false, e
	}
	switch receipt.State {
	case "pending":
		return false, nil
	case "applied":
		return true, r.Local.SetHistoryState(ctx, day, "confirmed")
	case "rejected":
		switch receipt.Reason {
		case "superseded":
			return true, r.Local.SetHistoryState(ctx, day, "confirmed")
		case "invalid":
			return false, &RefusalError{Validation: receipt.Validation}
		case "day_still_hot", "checksum_mismatch":
			if e = r.Local.SetHistoryState(ctx, day, "reading"); e != nil {
				return false, e
			}
			if receipt.Reason == "day_still_hot" {
				return false, ErrDayHot
			}
			return false, ErrChecksum
		}
	}
	return false, ErrCold
}

// Progress weights actual civil-hour durations, rather than month/day counts.
// The covered period is history_from through D-2, including the initial month.
// MonthsDone counts completed past calendar months, not the open current month.
// D0/D-1 belong to hot and are not claimed as cold coverage.
func Progress(today, from, zone string, days []spool.HistoryDay) (*agentcontrol.SyncHistory, bool, error) {
	d, e := time.Parse(time.DateOnly, today)
	f, fe := time.Parse(time.DateOnly, from)
	loc, le := time.LoadLocation(zone)
	if e != nil || fe != nil || le != nil {
		return nil, false, ErrCold
	}
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	done := map[string]bool{}
	for _, day := range days {
		done[day.Day] = day.State == "confirmed"
	}
	initial := false
	for x := first; !x.After(d.AddDate(0, 0, -2)); x = x.AddDate(0, 0, 1) {
		if !done[x.Format(time.DateOnly)] {
			initial = true
		}
	}
	months := (first.Year()-f.Year())*12 + int(first.Month()-f.Month())
	if months < 1 {
		return nil, initial, nil
	}
	h := &agentcontrol.SyncHistory{MonthsTarget: months}
	var total, covered int64
	periodFrom := f
	if periodFrom.After(first) {
		periodFrom = first
	}
	for x := periodFrom; !x.After(d.AddDate(0, 0, -2)); x = x.AddDate(0, 0, 1) {
		local := time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, loc)
		hours := int64(local.AddDate(0, 0, 1).Sub(local) / time.Hour)
		total += hours
		if done[x.Format(time.DateOnly)] {
			covered += hours
		}
	}
	for month := first.AddDate(0, -1, 0); !month.Before(time.Date(f.Year(), f.Month(), 1, 0, 0, 0, 0, time.UTC)); month = month.AddDate(0, -1, 0) {
		complete := true
		for x := month; x.Before(month.AddDate(0, 1, 0)); x = x.AddDate(0, 0, 1) {
			if x.Before(f) {
				continue
			}
			if !done[x.Format(time.DateOnly)] {
				complete = false
			}
		}
		if complete {
			h.MonthsDone++
		}
	}
	if total > 0 {
		h.Percent = int(100 * covered / total)
	}
	return h, initial, nil
}
