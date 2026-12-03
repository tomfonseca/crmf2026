package salesingest

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/jackc/pgx/v5"

	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TargetResolver is server configuration, not upload data. It must check the
// exact tenant/store/device binding and return that tenant's restricted pool and
// configured ERP filial. No fallback pool or inferred filial is supplied here.
type TargetResolver func(context.Context, rawbatch.Reference) (*pgxpool.Pool, int32, error)

type Receiver struct {
	raw     *rawreceive.Service
	resolve TargetResolver
}

func NewReceiver(raw *rawreceive.Service, resolve TargetResolver) (*Receiver, error) {
	if raw == nil || resolve == nil {
		return nil, ErrBatch
	}
	return &Receiver{raw, resolve}, nil
}

// CaptureAuthorization refuses an already occupied day BEFORE ERP business I/O,
// including a prior assisted import. It never authorizes reusing that old lot.
func (r *Receiver) CaptureAuthorization(ctx context.Context, token string) (rawprotocol.CaptureAuthorization, error) {
	a, e := r.raw.CaptureAuthorization(ctx, token)
	if e != nil {
		return a, e
	}
	pool, filial, e := r.resolve(ctx, rawbatch.Reference{TenantID: a.TenantID, StoreID: a.StoreID, DeviceID: a.DeviceID})
	if e != nil || filial != a.SourceStore {
		return rawprotocol.CaptureAuthorization{}, ErrBatch
	}
	var occupied bool
	e = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ingested_sales_batches WHERE store_id=$1 AND announcement->>'window_from'=$2) OR EXISTS(SELECT 1 FROM fact_sale_item WHERE store_id=$1 AND business_date=$2::date) OR EXISTS(SELECT 1 FROM agg_store_day WHERE store_id=$1 AND business_date=$2::date) OR EXISTS(SELECT 1 FROM store_day_coverage WHERE store_id=$1 AND business_date=$2::date)`, a.StoreID, a.Day).Scan(&occupied)
	if e != nil {
		return rawprotocol.CaptureAuthorization{}, e
	}
	if occupied {
		return rawprotocol.CaptureAuthorization{}, ErrConflict
	}
	return a, nil
}

// Inspect checks the original tenant ledger without reimporting SQL. A missing
// row is not permission to repeat an uncertain process attempt.
func (r *Receiver) Inspect(ctx context.Context, token string, batch uuid.UUID) (rawprotocol.Processing, error) {
	status, e := r.raw.Inspect(ctx, token, batch, false)
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	ref, a, _, e := r.raw.ReadReceived(ctx, token, batch)
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	pool, filial, e := r.resolve(ctx, ref)
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	encoded, e := json.Marshal(a)
	if e != nil {
		return rawprotocol.Processing{}, ErrBatch
	}
	var same bool
	e = pool.QueryRow(ctx, `SELECT store_id=$2 AND source_filial=$3 AND source_sha256=$4 AND announcement=$5::jsonb FROM ingested_sales_batches WHERE batch_id=$1`, batch, ref.StoreID, filial, a.SHA256, encoded).Scan(&same)
	if errors.Is(e, pgx.ErrNoRows) {
		return rawprotocol.Processing{Receipt: status}, nil
	}
	if e != nil {
		return rawprotocol.Processing{}, e
	}
	if !same {
		return rawprotocol.Processing{}, ErrConflict
	}
	return rawprotocol.Processing{Receipt: status, Processed: true}, nil
}

// Process explicitly processes the original received batch, not a new capture
// or retransmission. Raw receipt and analytical processing remain distinct.
func (r *Receiver) Process(ctx context.Context, token string, batch uuid.UUID) (Report, error) {
	ref, announcement, data, e := r.raw.ReadReceived(ctx, token, batch)
	if e != nil {
		return Report{}, e
	}
	pool, filial, e := r.resolve(ctx, ref)
	if e != nil {
		return Report{}, e
	}
	d, e := Decode(ctx, filial, announcement, data)
	if e != nil {
		return Report{}, e
	}
	return Import(ctx, pool, ref.StoreID, ref.BatchID, d)
}
