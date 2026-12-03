package salesingest

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Import uses an explicitly tenant-bound pool and server-resolved store/batch
// IDs. It does not select a tenant from payload or create dimensions with fake
// catalog attributes. Product source references have NULL unknown attributes.
// The prototype admits one first capture per store/day, never silently replaces
// previous facts or declares coverage. An uncertain commit is not permission to
// resubmit: inspect the original batch ID before any further write.
func Import(ctx context.Context, pool *pgxpool.Pool, store, batch uuid.UUID, d Decoded) (Report, error) {
	if pool == nil || store == uuid.Nil || batch == uuid.Nil || !d.valid {
		return Report{}, ErrBatch
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return Report{}, e
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Serialize admissions for this store without a new distributed component.
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, store.String()); e != nil {
		return Report{}, e
	}
	announcement, _ := json.Marshal(d.announcement)
	var same bool
	e = tx.QueryRow(ctx, `SELECT store_id=$2 AND source_filial=$3 AND source_sha256=$4 AND announcement=$5::jsonb FROM ingested_sales_batches WHERE batch_id=$1`, batch, store, d.filial, d.announcement.SHA256, announcement).Scan(&same)
	if e == nil {
		if !same {
			return Report{}, ErrConflict
		}
		if e = tx.Commit(ctx); e != nil {
			return Report{}, e
		}
		return d.Report(), nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Report{}, e
	}
	var occupied bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fact_sale_item WHERE store_id=$1 AND business_date=$2::date) OR EXISTS(SELECT 1 FROM ingested_sales_batches WHERE store_id=$1 AND announcement->>'window_from'=($2::date)::text) OR EXISTS(SELECT 1 FROM store_day_coverage WHERE store_id=$1 AND business_date=$2::date) OR EXISTS(SELECT 1 FROM agg_store_day WHERE store_id=$1 AND business_date=$2::date)`, store, d.announcement.WindowFrom).Scan(&occupied)
	if e != nil {
		return Report{}, e
	}
	if occupied {
		return Report{}, ErrConflict
	}
	for _, item := range d.items {
		var product int64
		e = tx.QueryRow(ctx, `INSERT INTO dim_product(store_id,source_product_id) VALUES($1,$2) ON CONFLICT(store_id,source_product_id) DO UPDATE SET source_product_id=EXCLUDED.source_product_id RETURNING product_key`, store, item.ProductID).Scan(&product)
		if e != nil {
			return Report{}, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO fact_sale_item(store_id,source_row_key,source_sale_key,business_date,sold_at,product_key,quantity,gross_amount,discount_amount,net_amount,cost_status,status,source_batch_id) VALUES($1,$2,$3,$4::date,$5::timestamptz,$6,$7::numeric,$8::numeric,$9::numeric,$10::numeric,'unvalidated','sold',$11)`, store, item.RowKey, item.SaleKey, item.Day, item.SoldAt, product, item.Quantity, item.Gross, item.Discount, item.Net, batch)
		if e != nil {
			return Report{}, e
		}
	}
	for _, day := range d.summary.Stores {
		_, e = tx.Exec(ctx, `INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,cost_status,last_sale_at,data_as_of) VALUES($1,$2::date,$3::numeric,$4::numeric,$5::numeric,$6::numeric,$7,'unvalidated',$8,statement_timestamp())`, store, day.Day, day.Gross, day.Discount, day.Net, day.Quantity, day.Coupons, day.LastSaleAt)
		if e != nil {
			return Report{}, e
		}
	}
	// No seller/group aggregates are manufactured from unknown identities.
	// No store_day_coverage row is written: raw EOF does not approve full-day coverage.
	_, e = tx.Exec(ctx, `INSERT INTO store_dataset_status(store_id,dataset,status,validation_status,last_received_at,last_processed_at,reason_code) VALUES($1,'sales','processed','unvalidated',statement_timestamp(),statement_timestamp(),'prototype_sold_subset') ON CONFLICT(store_id,dataset) DO UPDATE SET status=EXCLUDED.status,validation_status=EXCLUDED.validation_status,last_received_at=EXCLUDED.last_received_at,last_processed_at=EXCLUDED.last_processed_at,reason_code=EXCLUDED.reason_code`, store)
	if e != nil {
		return Report{}, e
	}
	raw, e := json.Marshal(d.rows)
	if e != nil {
		return Report{}, e
	}
	report := d.Report()
	reportJSON, e := json.Marshal(report)
	if e != nil {
		return Report{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO ingested_sales_batches(batch_id,store_id,source_filial,source_sha256,announcement,raw_rows,report) VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7::jsonb)`, batch, store, d.filial, d.announcement.SHA256, announcement, raw, reportJSON)
	if e != nil {
		return Report{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Report{}, e
	}
	return report, nil
}
