package app

import (
	"context"
	"github.com/crmf/crmf/internal/server/db/tenant"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func readDashSnapshot(ctx context.Context, pool *pgxpool.Pool, args tenant.DashboardSnapshotParams) ([]byte, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	raw, err := tenant.New(tx).DashboardSnapshot(ctx, args)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return raw, nil
}
