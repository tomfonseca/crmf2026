package app

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"time"
)

type StoreReadPools interface {
	ReadStore(context.Context, uuid.UUID, func(pgx.Tx) error) error
}
type ReceivedSales struct {
	State    string    `json:"state"`
	BatchID  uuid.UUID `json:"batch_id"`
	Date     string    `json:"date"`
	Gross    string    `json:"gross"`
	Discount string    `json:"discount"`
	Net      string    `json:"net"`
	Quantity string    `json:"quantity"`
	Coupons  string    `json:"coupons"`
	DataAsOf string    `json:"data_as_of"`
}
type ReceivedSalesReader struct {
	pools  StoreReadPools
	batch  uuid.UUID
	latest bool
}

// Only the operator-configured, explicitly approved prototype batch is shown.
// This is NOT personal performance or a bypass for arbitrary historical queries.
func NewReceivedSalesReader(pools StoreReadPools, batch uuid.UUID) *ReceivedSalesReader {
	return &ReceivedSalesReader{pools: pools, batch: batch}
}

// NewLatestReceivedSalesReader is explicit runtime opt-in for the bounded first
// automatic cycle. Scope is still checked by ReadStore; no personal attribution.
func NewLatestReceivedSalesReader(pools StoreReadPools) *ReceivedSalesReader {
	return &ReceivedSalesReader{pools: pools, latest: true}
}
func (r *ReceivedSalesReader) Read(ctx context.Context, store uuid.UUID) *ReceivedSales {
	if !r.enabled() {
		return nil
	}
	out := &ReceivedSales{State: "processed_unvalidated", BatchID: r.batch}
	var asOf time.Time
	err := r.pools.ReadStore(ctx, store, func(tx pgx.Tx) error {
		query := `SELECT b.batch_id, a.business_date::text, a.gross_amount::text,
  a.discount_amount::text, a.net_amount::text, a.quantity::text, a.coupons::text, a.data_as_of
  FROM ingested_sales_batches b JOIN agg_store_day a ON a.store_id=b.store_id
  AND a.business_date=(b.announcement->>'window_from')::date
  WHERE b.batch_id=$1 AND b.store_id=$2`
		args := []any{r.batch, store}
		if r.latest {
			query = `SELECT b.batch_id, a.business_date::text,a.gross_amount::text,a.discount_amount::text,a.net_amount::text,a.quantity::text,a.coupons::text,a.data_as_of
    FROM ingested_sales_batches b JOIN agg_store_day a ON a.store_id=b.store_id AND a.business_date=(b.announcement->>'window_from')::date
    WHERE b.store_id=$1 ORDER BY b.processed_at DESC,b.batch_id DESC LIMIT 1`
			args = []any{store}
		}
		return tx.QueryRow(ctx, query, args...).Scan(&out.BatchID, &out.Date, &out.Gross, &out.Discount, &out.Net, &out.Quantity, &out.Coupons, &asOf)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return &ReceivedSales{State: "unavailable", BatchID: r.batch}
	}
	out.DataAsOf = asOf.UTC().Format(time.RFC3339Nano)
	return out
}
func (s *StoreCatalog) WithReceivedSales(r *ReceivedSalesReader) *StoreCatalog {
	copy := *s
	copy.received = r
	if r != nil {
		copy.batchPools = r.pools
	}
	return &copy
}
func (d *Dashboard) WithReceivedSales(r *ReceivedSalesReader) *Dashboard {
	copy := *d
	copy.received = r
	return &copy
}
