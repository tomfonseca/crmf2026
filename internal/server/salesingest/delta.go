package salesingest

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrTenantUpgrade = errors.New("delta ingestion requires tenant migration 00004")

func (r *Receiver) Inline(ctx context.Context, token string, request uuid.UUID, metadata, body io.Reader) (rawprotocol.Processing, error) {
	return r.raw.Inline(ctx, token, request, metadata, body, func(ctx context.Context, ref rawbatch.Reference, a batchmeta.Announcement, data []byte) error {
		_, e := r.processReceived(ctx, ref, a, data)
		return e
	})
}

func (r *Receiver) processReceived(ctx context.Context, ref rawbatch.Reference, a batchmeta.Announcement, data []byte) (Report, error) {
	finish := beginHot()
	defer finish()
	pool, filial, e := r.resolve(ctx, ref)
	if e != nil {
		return Report{}, e
	}
	d, e := Decode(ctx, filial, a, data)
	if e != nil {
		return Report{}, e
	}
	if a.Version == 1 {
		return Import(ctx, pool, ref.StoreID, ref.BatchID, d)
	}
	return applyDelta(ctx, pool, ref.StoreID, ref.BatchID, d)
}

// applyDelta locks before reading the ledger, including replays of an OLD batch
// after a newer correction. Row equality alone cannot prevent that regression.
func applyDelta(ctx context.Context, pool *pgxpool.Pool, store, batch uuid.UUID, d Decoded) (Report, error) {
	if pool == nil || store == uuid.Nil || batch == uuid.Nil || !d.valid || d.announcement.Version != 2 || d.announcement.Mode != "delta" {
		return Report{}, ErrBatch
	}
	tx, e := pool.Begin(ctx)
	if e != nil {
		return Report{}, e
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var ready bool
	if e = tx.QueryRow(ctx, `SELECT to_regclass('source_sale_rows') IS NOT NULL AND to_regclass('source_sale_row_changes') IS NOT NULL`).Scan(&ready); e != nil {
		return Report{}, e
	}
	if !ready {
		return Report{}, ErrTenantUpgrade
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, store.String()); e != nil {
		return Report{}, e
	}
	announcement, _ := json.Marshal(d.announcement)
	var same bool
	var saved []byte
	e = tx.QueryRow(ctx, `SELECT store_id=$2 AND source_filial=$3 AND source_sha256=$4 AND announcement=$5::jsonb,report FROM ingested_sales_batches WHERE batch_id=$1`, batch, store, d.filial, d.announcement.SHA256, announcement).Scan(&same, &saved)
	if e == nil {
		if !same {
			return Report{}, ErrConflict
		}
		var report Report
		if e = json.Unmarshal(saved, &report); e != nil {
			return Report{}, ErrBatch
		}
		return report, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Report{}, e
	}
	if _, e = applyRowsTx(ctx, tx, store, batch, d.filial, d.rows); e != nil {
		return Report{}, e
	}
	report := d.Report()
	raw, e := json.Marshal(d.rows)
	if e != nil {
		return Report{}, e
	}
	encoded, e := json.Marshal(report)
	if e != nil {
		return Report{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO ingested_sales_batches(batch_id,store_id,source_filial,source_sha256,announcement,raw_rows,report) VALUES($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7::jsonb)`, batch, store, d.filial, d.announcement.SHA256, announcement, raw, encoded)
	if e != nil {
		return Report{}, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Report{}, e
	}
	return report, nil
}
