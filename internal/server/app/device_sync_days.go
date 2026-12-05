package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeviceHistoryDay is central evidence, not heartbeat telemetry. Unknown days
// carry neither a fabricated timestamp nor a zero row count.
type DeviceHistoryDay struct {
	Day    string     `json:"day"`
	Result string     `json:"result"`
	At     *time.Time `json:"at,omitempty"`
	Rows   *int64     `json:"rows,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

type HistoryLastError struct {
	Day     string    `json:"day"`
	BatchID uuid.UUID `json:"batch_id"`
	At      time.Time `json:"at"`
	Reason  string    `json:"reason"`
}

// The window ends at the newest known business day (not the reception date).
// A backfill received in December for August must still be visible. Reads are
// bounded to 40 distinct days per source and respect frozen revoked devices.
func (s *StoreCatalog) deviceHistoryDays(ctx context.Context, store, device uuid.UUID, asOf time.Time, out *DeviceSyncDetail) error {
	if e := s.pool.QueryRow(ctx, `SELECT min(day)::text FROM core.cold_generations WHERE store_id=$1 AND device_id=$2 AND created_at<=$3 AND finished_at<=$3 AND state IN ('applied','rejected')`, store, device, asOf).Scan(&out.HistoryOldestDay); e != nil {
		return ErrStoreUnavailable
	}
	var last HistoryLastError
	e := s.pool.QueryRow(ctx, `SELECT g.day::text,p.batch_id,g.finished_at,g.reason
 FROM core.cold_generations g JOIN core.cold_parts p USING(device_id,day,generation)
 WHERE g.store_id=$1 AND g.device_id=$2 AND g.finished_at<=$3 AND g.state='rejected' AND g.reason<>'superseded'
 AND NOT EXISTS(SELECT 1 FROM core.cold_generations newer WHERE newer.device_id=g.device_id AND newer.day=g.day AND newer.created_at>g.created_at AND newer.created_at<=$3)
 ORDER BY g.finished_at DESC,g.generation DESC,p.part LIMIT 1`, store, device, asOf).Scan(&last.Day, &last.BatchID, &last.At, &last.Reason)
	if e != nil && e != pgx.ErrNoRows {
		return ErrStoreUnavailable
	}
	if e == nil {
		out.HistoryLastError = &last
	}
	days := map[string]DeviceHistoryDay{}
	latest := ""
	put := func(d DeviceHistoryDay) {
		days[d.Day] = d
		if d.Day > latest {
			latest = d.Day
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON(g.day) g.day::text,
 CASE WHEN g.finished_at>$3 THEN 'pending' ELSE g.state END,
 CASE WHEN g.finished_at<=$3 THEN g.finished_at ELSE g.created_at END,
 (g.announcement->>'day_rows')::bigint,
 CASE WHEN g.finished_at<=$3 THEN COALESCE(g.reason,'') ELSE '' END
 FROM core.cold_generations g
 WHERE g.store_id=$1 AND g.device_id=$2 AND g.created_at<=$3
 AND g.day<=($3::timestamptz AT TIME ZONE 'America/Sao_Paulo')::date
 ORDER BY g.day DESC,g.created_at DESC,g.generation DESC LIMIT 40`, store, device, asOf)
	if err != nil {
		return ErrStoreUnavailable
	}
	for rows.Next() {
		var d DeviceHistoryDay
		if err = rows.Scan(&d.Day, &d.Result, &d.At, &d.Rows, &d.Reason); err != nil {
			break
		}
		if d.Result == "rejected" {
			d.Result = "failed"
		}
		if d.Result == "applied" && d.Rows != nil && *d.Rows == 0 {
			d.Result = "empty"
		}
		put(d)
	}
	rows.Close()
	if err != nil || rows.Err() != nil {
		return ErrStoreUnavailable
	}
	// Store coverage is the definitive application proof, including zero-row days.
	if s.batchPools != nil {
		err = s.batchPools.ReadStore(ctx, store, func(tx pgx.Tx) error {
			r, e := tx.Query(ctx, `SELECT business_date::text,status,source_row_count,processed_at FROM store_day_coverage
 WHERE store_id=$1 AND processed_at<=$2
 AND business_date<=($2::timestamptz AT TIME ZONE 'America/Sao_Paulo')::date
 ORDER BY business_date DESC LIMIT 40`, store, asOf)
			if e != nil {
				return e
			}
			defer r.Close()
			for r.Next() {
				var d DeviceHistoryDay
				var status string
				if e = r.Scan(&d.Day, &status, &d.Rows, &d.At); e != nil {
					return e
				}
				if status == "complete" {
					d.Result = "applied"
					if *d.Rows == 0 {
						d.Result = "empty"
					}
					put(d)
				} else if _, exists := days[d.Day]; !exists {
					d.Result = "pending"
					put(d)
				}
			}
			return r.Err()
		})
		if err != nil {
			return ErrStoreUnavailable
		}
	} else if len(days) > 0 {
		return ErrStoreUnavailable
	}
	// v5 can explain work that never reached the central registry. It cannot
	// replace a central application/refusal with a stale local observation.
	if out.SyncTelemetry != nil {
		for _, d := range out.SyncTelemetry.HistoryDays {
			if _, exists := days[d.Day]; exists {
				continue
			}
			at, e := time.Parse(time.RFC3339, d.At)
			if e != nil || at.After(asOf) || d.Day > asOf.In(coldZone()).Format(time.DateOnly) {
				continue
			}
			n := d.Rows
			put(DeviceHistoryDay{Day: d.Day, Result: d.Result, At: &at, Rows: &n})
		}
	}
	end := asOf.In(coldZone())
	if latest != "" {
		end, err = time.ParseInLocation(time.DateOnly, latest, coldZone())
		if err != nil {
			return ErrStoreUnavailable
		}
	}
	out.HistoryDays = make([]DeviceHistoryDay, 0, 40)
	for i := 39; i >= 0; i-- {
		day := end.AddDate(0, 0, -i).Format(time.DateOnly)
		d, ok := days[day]
		if !ok {
			d = DeviceHistoryDay{Day: day, Result: "missing"}
		}
		out.HistoryDays = append(out.HistoryDays, d)
	}
	return nil
}
