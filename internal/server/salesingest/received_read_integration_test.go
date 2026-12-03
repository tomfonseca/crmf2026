//go:build integration

package salesingest

import (
	"context"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
)

type receivedTestPools struct{ pool *pgxpool.Pool }

func (p receivedTestPools) ReadStore(ctx context.Context, _ uuid.UUID, read func(pgx.Tx) error) error {
	tx, e := p.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if e = read(tx); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func TestReceivedStoreTotalsReadBack(t *testing.T) {
	p := tenantFixture(t)
	ctx := context.Background()
	store, batch := uuid.New(), uuid.New()
	a, b := wire(t, []rawsales.Row{sourceRow("1"), sourceRow("2")})
	decoded, e := Decode(ctx, 4, a, b)
	if e != nil {
		t.Fatal(e)
	}
	_, e = Import(ctx, p, store, batch, decoded)
	if e != nil {
		t.Fatal(e)
	}
	reader := app.NewReceivedSalesReader(receivedTestPools{p}, batch)
	got := reader.Read(ctx, store)
	if got == nil || got.State != "processed_unvalidated" || got.Net != decoded.Report().Summary.Stores[0].Net || got.BatchID != batch || got.Date == "" {
		t.Fatalf("aggregate/ledger readback: %+v", got)
	}
	if reader.Read(ctx, uuid.New()) != nil {
		t.Fatal("other store received this batch")
	}
	if app.NewReceivedSalesReader(receivedTestPools{p}, uuid.New()).Read(ctx, store) != nil {
		t.Fatal("other batch selected")
	}
	if app.NewReceivedSalesReader(receivedTestPools{p}, uuid.Nil).Read(ctx, store) != nil {
		t.Fatal("disabled prototype read")
	}
}
