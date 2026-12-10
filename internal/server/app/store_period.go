package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadStorePeriod is the shared store×period read model for performance and
// overview. The caller must authorize store and clamp the range to plan/local
// today first. It reads aggregates only, in a read-only snapshot; no batch or
// seller selection and no dataset-wide validation gate hides historical days.
func ReadStorePeriod(ctx context.Context, pool *pgxpool.Pool, store uuid.UUID, from, to string) ([]DashDay, error) {
	if _, _, err := ParseDashboardDates(from, to); err != nil {
		return nil, err
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	days, err := readStorePeriodTx(ctx, tx, store, from, to)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return days, nil
}

// The caller supplies a read-only snapshot and an authorized, clamped range.
func readStorePeriodTx(ctx context.Context, tx pgx.Tx, store uuid.UUID, from, to string) ([]DashDay, error) {
	rows, err := tx.Query(ctx, `SELECT d::date::text,
 CASE WHEN c.status='complete' THEN 'complete' WHEN a.store_id IS NOT NULL THEN 'partial' ELSE 'none' END,
 COALESCE(to_char(c.coverage_from AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''), COALESCE(to_char(c.coverage_until AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''),
 COALESCE(to_char(a.data_as_of AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),''),
 a.gross_amount::text,a.discount_amount::text,a.net_amount::text,a.quantity::text,a.coupons::text,
 CASE WHEN a.cost_status='complete' THEN a.cost_amount::text END
 FROM generate_series($2::date::timestamp,$3::date::timestamp,interval '1 day') d
 LEFT JOIN agg_store_day a ON a.store_id=$1 AND a.business_date=d::date
 LEFT JOIN store_day_coverage c ON c.store_id=$1 AND c.business_date=d::date
 ORDER BY d`, store, from, to)
	if err != nil {
		return nil, err
	}
	days := []DashDay{}
	for rows.Next() {
		var d DashDay
		if err = rows.Scan(&d.Date, &d.Coverage, &d.CoverageFrom, &d.CoverageUntil, &d.DataAsOf, &d.Gross, &d.Discount, &d.Net, &d.Quantity, &d.Coupons, &d.Cost); err != nil {
			rows.Close()
			return nil, err
		}
		d.StoreNet, d.StoreCoupons = d.Net, d.Coupons
		days = append(days, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return days, nil
}

func storeCoverage(days []DashDay) string {
	if len(days) == 0 {
		return "not_received"
	}
	for _, day := range days {
		if day.Coverage != "complete" {
			return "partial"
		}
	}
	return "complete"
}

// previousPeriod compares the same ordinal days in the previous civil month.
// If the start day does not exist there, there is no comparable interval.
func previousPeriod(from, to string) (string, string, bool) {
	f, _ := time.Parse(time.DateOnly, from)
	t, _ := time.Parse(time.DateOnly, to)
	first := time.Date(f.Year(), f.Month()-1, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	if f.Day() > last.Day() {
		return "", "", false
	}
	return first.AddDate(0, 0, f.Day()-1).Format(time.DateOnly),
		first.AddDate(0, 0, min(t.Day(), last.Day())-1).Format(time.DateOnly), true
}
