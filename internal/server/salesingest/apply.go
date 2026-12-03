package salesingest

// ApplyRows and Import use the same source row/sale/product keys. A day first
// loaded by Import can later be corrected by ApplyRows, without duplicating
// facts. Import remains the v1 first-capture path; v2 uses the transactional
// delta ledger. Neither path establishes coverage or deletion authority.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"

	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ApplyReport struct {
	Received, Unchanged, Inserted, Updated, DaysReprojected int
}

type preparedRow struct {
	mappedRow
	cells []byte
	hash  string
}

// ApplyRows atomically applies bounded raw rows to an explicitly tenant-bound
// pool. Store, batch and filial come from trusted server configuration. Version
// hashes detect equality, not recency: conflicting versions are last-applied
// wins; this function cannot infer source chronology from batch UUIDs.
func ApplyRows(ctx context.Context, pool *pgxpool.Pool, store, batch uuid.UUID, filial int32, rows []rawsales.Row) (ApplyReport, error) {
	if pool == nil || store == uuid.Nil || batch == uuid.Nil || len(rows) > rawsales.MaxRows {
		return ApplyReport{}, ErrBatch
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return ApplyReport{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	report, err := applyRowsTx(ctx, tx, store, batch, filial, rows)
	if err != nil {
		return ApplyReport{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ApplyReport{}, err
	}
	return report, nil
}

// applyRowsTx is also used by delta ingestion so its ledger and all row changes
// commit together. No-regression requires once-per-batch application here AND
// one in-flight batch per store in the agent (E12); hashes are not a sequence.
func applyRowsTx(ctx context.Context, tx pgx.Tx, store, batch uuid.UUID, filial int32, rows []rawsales.Row) (ApplyReport, error) {
	mapper, err := newRowMapper(filial)
	if err != nil {
		return ApplyReport{}, err
	}
	prepared := make([]preparedRow, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	// Validate and freeze caller-owned cells before taking the store lock.
	for _, row := range rows {
		if err = ctx.Err(); err != nil {
			return ApplyReport{}, err
		}
		mapped, e := mapper.mapRow(row)
		if e != nil || seen[mapped.movement] {
			return ApplyReport{}, ErrBatch
		}
		seen[mapped.movement] = true
		cells, e := json.Marshal(row.Cells())
		if e != nil {
			return ApplyReport{}, e
		}
		prepared = append(prepared, preparedRow{mapped, cells, rawsales.VersionHash(row)})
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, store.String()); err != nil {
		return ApplyReport{}, err
	}
	report := ApplyReport{Received: len(rows)}
	days := map[string]bool{}
	for _, row := range prepared {
		var oldHash, oldDay *string
		oldFilial := filial
		err = tx.QueryRow(ctx, `SELECT version_hash,business_date::text,source_filial FROM source_sale_rows WHERE store_id=$1 AND movement_id=$2`, store, row.movement).Scan(&oldHash, &oldDay, &oldFilial)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ApplyReport{}, err
		}
		if oldHash != nil && *oldHash == row.hash {
			report.Unchanged++
			continue
		}
		if oldHash == nil {
			report.Inserted++
		} else {
			report.Updated++
		}
		if oldDay != nil {
			days[*oldDay] = true
		}
		days[row.day] = true
		if _, err = tx.Exec(ctx, `INSERT INTO source_sale_rows(store_id,movement_id,source_filial,cells,version_hash,business_date,first_batch_id,last_batch_id) VALUES($1,$2,$3,$4::jsonb,$5,$6::date,$7,$7) ON CONFLICT(store_id,movement_id) DO UPDATE SET source_filial=EXCLUDED.source_filial,cells=EXCLUDED.cells,version_hash=EXCLUDED.version_hash,business_date=EXCLUDED.business_date,last_batch_id=EXCLUDED.last_batch_id,updated_at=statement_timestamp()`, store, row.movement, filial, row.cells, row.hash, row.day, batch); err != nil {
			return ApplyReport{}, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO source_sale_row_changes(store_id,movement_id,old_hash,new_hash,batch_id) VALUES($1,$2,$3,$4,$5)`, store, row.movement, oldHash, row.hash, batch); err != nil {
			return ApplyReport{}, err
		}
		// RETURNING also captures the old day of an Import-only fact, for which no
		// source_sale_rows record exists yet. A filial rebinding changes the row key.
		oldKey := "linxbig/movment/" + strconv.FormatInt(int64(oldFilial), 10) + "/" + strconv.FormatInt(row.movement, 10)
		var factDay string
		err = tx.QueryRow(ctx, `DELETE FROM fact_sale_item WHERE store_id=$1 AND source_row_key=$2 RETURNING business_date::text`, store, oldKey).Scan(&factDay)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ApplyReport{}, err
		}
		if err == nil {
			days[factDay] = true
		}
		if row.sold {
			item := row.item
			var product int64
			err = tx.QueryRow(ctx, `INSERT INTO dim_product(store_id,source_product_id) VALUES($1,$2) ON CONFLICT(store_id,source_product_id) DO UPDATE SET source_product_id=EXCLUDED.source_product_id RETURNING product_key`, store, item.ProductID).Scan(&product)
			if err != nil {
				return ApplyReport{}, err
			}
			_, err = tx.Exec(ctx, `INSERT INTO fact_sale_item(store_id,source_row_key,source_sale_key,business_date,sold_at,product_key,quantity,gross_amount,discount_amount,net_amount,cost_status,status,source_batch_id) VALUES($1,$2,$3,$4::date,$5::timestamptz,$6,$7::numeric,$8::numeric,$9::numeric,$10::numeric,'unvalidated','sold',$11)`, store, item.RowKey, item.SaleKey, item.Day, item.SoldAt, product, item.Quantity, item.Gross, item.Discount, item.Net, batch)
			if err != nil {
				return ApplyReport{}, err
			}
		}
	}
	ordered := make([]string, 0, len(days))
	for day := range days {
		ordered = append(ordered, day)
	}
	sort.Strings(ordered)
	for _, day := range ordered {
		if err = reprojectDay(ctx, tx, store, day); err != nil {
			return ApplyReport{}, err
		}
	}
	report.DaysReprojected = len(days)
	if report.Inserted+report.Updated > 0 || len(rows) == 0 {
		_, err = tx.Exec(ctx, `INSERT INTO store_dataset_status(store_id,dataset,status,validation_status,last_received_at,last_processed_at,reason_code) VALUES($1,'sales','processed','unvalidated',statement_timestamp(),statement_timestamp(),'prototype_sold_subset') ON CONFLICT(store_id,dataset) DO UPDATE SET status=EXCLUDED.status,validation_status=EXCLUDED.validation_status,last_received_at=EXCLUDED.last_received_at,last_processed_at=EXCLUDED.last_processed_at,reason_code=EXCLUDED.reason_code`, store)
		if err != nil {
			return ApplyReport{}, err
		}
	}
	return report, nil
}

func reprojectDay(ctx context.Context, tx pgx.Tx, store uuid.UUID, day string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM agg_store_day WHERE store_id=$1 AND business_date=$2::date`, store, day); err != nil {
		return err
	}
	// Full-day DISTINCT coupons, never batch/delta arithmetic. No zero day.
	_, err := tx.Exec(ctx, `INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,cost_status,last_sale_at,data_as_of)
 SELECT store_id,business_date,sum(gross_amount),sum(discount_amount),sum(net_amount),sum(quantity),count(DISTINCT source_sale_key),'unvalidated',max(sold_at),statement_timestamp()
 FROM fact_sale_item WHERE store_id=$1 AND business_date=$2::date AND status='sold' GROUP BY store_id,business_date`, store, day)
	return err
}
