package salesingest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (r *Receiver) EnableCold(cold *rawreceive.ColdService) { r.cold = cold }
func (r *Receiver) Cold() *rawreceive.ColdService           { return r.cold }

func (r *Receiver) RunCold(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if hotApplications.Load() != 0 {
				continue
			}
			bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
			work, finish, ok := startCold(bounded)
			if !ok {
				cancel()
				continue
			}
			err := r.cold.WorkOne(work, func(ctx context.Context, parts []rawreceive.ColdPart, today string, hot []uuid.UUID) (rawreceive.ColdReceipt, error) {
				if len(parts) == 0 {
					return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: validationIssue(invalid("parts_empty", "parts"), 0, 0)}, nil
				}
				pool, filial, e := r.resolve(ctx, parts[0].Reference)
				if e != nil {
					return rawreceive.ColdReceipt{}, e
				}
				return applyCold(ctx, pool, filial, parts, today, hot)
			})
			finish()
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Warn("cold application deferred", "code", "cold_retry")
			}
		}
	}
}

func applyCold(ctx context.Context, pool *pgxpool.Pool, filial int32, parts []rawreceive.ColdPart, today string, hot []uuid.UUID) (rawreceive.ColdReceipt, error) {
	pending := rawreceive.ColdReceipt{State: "pending"}
	reject := func(reason string) (rawreceive.ColdReceipt, error) {
		return rawreceive.ColdReceipt{State: "rejected", Reason: reason}, nil
	}
	a := parts[0].Announcement
	ref := parts[0].Reference
	date, e := time.Parse("2006-01-02", today)
	if e != nil {
		return pending, e
	}
	if a.WindowFrom > date.AddDate(0, 0, -2).Format("2006-01-02") {
		return reject("day_still_hot")
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return pending, e
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var locked bool
	if e = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, ref.StoreID.String()).Scan(&locked); e != nil {
		return pending, e
	}
	if !locked || hotApplications.Load() != 0 {
		return pending, nil
	}
	// Reconcile every received hot batch against the analytical ledger under the
	// SAME store lock as hot. No raw receipt is mistaken for analytical application.
	var missing int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM unnest($1::uuid[]) b(id) WHERE NOT EXISTS(SELECT 1 FROM ingested_sales_batches i WHERE i.batch_id=b.id AND i.store_id=$2)`, hot, ref.StoreID).Scan(&missing); e != nil {
		return pending, e
	}
	if missing > 0 {
		return reject("day_still_hot")
	}
	var old string
	e = tx.QueryRow(ctx, `SELECT generation::text FROM cold_applied_days WHERE store_id=$1 AND business_date=$2::date`, ref.StoreID, a.WindowFrom).Scan(&old)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return pending, e
	}
	if old == a.Generation {
		return rawreceive.ColdReceipt{State: "applied"}, nil
	}
	if old > a.Generation {
		return reject("superseded")
	}
	var sum rawsales.Checksum
	ids := []int64{}
	keys := []string{}
	seen := map[int64]bool{}
	mapper, e := newRowMapper(filial)
	if e != nil {
		return pending, e
	}
	for i, p := range parts {
		if p.Announcement.Part != i+1 || p.Announcement.Parts != len(parts) {
			return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: validationIssue(invalid("part_sequence", "part"), i+1, 0)}, nil
		}
		d, e := Decode(ctx, filial, p.Announcement, p.Data)
		if e != nil {
			if ctx.Err() != nil {
				return pending, ctx.Err()
			}
			return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: validationIssue(e, i+1, 0)}, nil
		}
		block := rawsales.Sum(d.rows)
		sum.Count += block.Count
		sum.Sum += block.Sum
		sum.Xor ^= block.Xor
		for rowIndex, row := range d.rows {
			m, e := mapper.mapRow(row)
			if e != nil || seen[m.movement] {
				if e == nil {
					e = invalid("duplicate_movement", "movment_id")
				}
				return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: validationIssue(e, i+1, rowIndex+1)}, nil
			}
			seen[m.movement] = true
			ids = append(ids, m.movement)
			keys = append(keys, m.key)
		}
	}
	if sum.Count != a.DayRows || sum.Count != a.DayChecksum.Count || sum.Sum != a.DayChecksum.Sum || sum.Xor != a.DayChecksum.Xor {
		return reject("checksum_mismatch")
	}
	// Reject identity movement across another day, never erase unrelated facts.
	var collision bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM source_sale_rows WHERE store_id=$1 AND movement_id=ANY($2::bigint[]) AND business_date IS DISTINCT FROM $3::date) OR EXISTS(SELECT 1 FROM fact_sale_item WHERE store_id=$1 AND source_row_key=ANY($4::text[]) AND business_date<>$3::date)`, ref.StoreID, ids, a.WindowFrom, keys).Scan(&collision); e != nil {
		return pending, e
	}
	if collision {
		return rawreceive.ColdReceipt{State: "rejected", Reason: "invalid", Validation: validationIssue(invalid("movement_other_day", "movment_id"), 0, 0)}, nil
	}
	_, e = tx.Exec(ctx, `INSERT INTO cold_day_archives(store_id,business_date,replaced_by,raw_rows,facts,aggregate,coverage)
 SELECT $1,$2::date,$3,
 coalesce((SELECT jsonb_agg(to_jsonb(s)) FROM source_sale_rows s WHERE store_id=$1 AND business_date=$2::date),'[]'),
 coalesce((SELECT jsonb_agg(to_jsonb(f)) FROM fact_sale_item f WHERE store_id=$1 AND business_date=$2::date),'[]'),
 coalesce((SELECT jsonb_agg(to_jsonb(g)) FROM agg_store_day g WHERE store_id=$1 AND business_date=$2::date),'[]'),
 coalesce((SELECT jsonb_agg(to_jsonb(c)) FROM store_day_coverage c WHERE store_id=$1 AND business_date=$2::date),'[]')`, ref.StoreID, a.WindowFrom, a.Generation)
	if e != nil {
		return pending, e
	}
	for _, query := range []string{
		`DELETE FROM fact_sale_item WHERE store_id=$1 AND business_date=$2::date`,
		`DELETE FROM source_sale_rows WHERE store_id=$1 AND business_date=$2::date`,
		`DELETE FROM agg_store_seller_day WHERE store_id=$1 AND business_date=$2::date`,
		`DELETE FROM agg_store_seller_group_day WHERE store_id=$1 AND business_date=$2::date`,
	} {
		if _, e = tx.Exec(ctx, query, ref.StoreID, a.WindowFrom); e != nil {
			return pending, e
		}
	}
	// Apply in bounded chunks inside this single transaction, then explicitly
	// reproject even a zero-row day (which must remove the previous aggregate).
	if sum.Count == 0 {
		if _, e = applyRowsTx(ctx, tx, ref.StoreID, uuid.MustParse(a.Generation), filial, nil); e != nil {
			return pending, e
		}
	}
	for _, p := range parts {
		d, e := Decode(ctx, filial, p.Announcement, p.Data)
		if e != nil {
			return pending, e
		}
		if _, e = applyRowsTx(ctx, tx, ref.StoreID, uuid.MustParse(a.Generation), filial, d.rows); e != nil {
			return pending, e
		}
	}
	if e = reprojectDay(ctx, tx, ref.StoreID, a.WindowFrom); e != nil {
		return pending, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id,processed_at)
 VALUES($1,$2::date,$2::date::timestamp AT TIME ZONE 'America/Sao_Paulo',($2::date+1)::timestamp AT TIME ZONE 'America/Sao_Paulo','complete',$3,$4,transaction_timestamp())
 ON CONFLICT(store_id,business_date) DO UPDATE SET coverage_from=excluded.coverage_from,coverage_until=excluded.coverage_until,status='complete',source_row_count=excluded.source_row_count,source_batch_id=excluded.source_batch_id,processed_at=excluded.processed_at`, ref.StoreID, a.WindowFrom, a.DayRows, a.Generation)
	if e != nil {
		return pending, e
	}
	for _, p := range parts {
		encoded, _ := json.Marshal(p.Announcement)
		d, e := Decode(ctx, filial, p.Announcement, p.Data)
		if e != nil {
			return pending, e
		}
		raw, _ := json.Marshal(d.rows)
		report, _ := json.Marshal(d.Report())
		if _, e = tx.Exec(ctx, `INSERT INTO ingested_sales_batches(batch_id,store_id,source_filial,source_sha256,announcement,raw_rows,report) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(batch_id) DO NOTHING`, p.Reference.BatchID, ref.StoreID, filial, p.Announcement.SHA256, encoded, raw, report); e != nil {
			return pending, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO cold_applied_days(store_id,business_date,generation,device_id) VALUES($1,$2::date,$3,$4) ON CONFLICT(store_id,business_date) DO UPDATE SET generation=excluded.generation,device_id=excluded.device_id,applied_at=statement_timestamp()`, ref.StoreID, a.WindowFrom, a.Generation, ref.DeviceID)
	if e != nil {
		return pending, e
	}
	if _, e = tx.Exec(ctx, `DELETE FROM cold_day_archives WHERE id IN (SELECT id FROM cold_day_archives WHERE retained_until<statement_timestamp() ORDER BY id LIMIT 100)`); e != nil {
		return pending, e
	}
	if e = tx.Commit(ctx); e != nil {
		return pending, e
	}
	return rawreceive.ColdReceipt{State: "applied"}, nil
}
