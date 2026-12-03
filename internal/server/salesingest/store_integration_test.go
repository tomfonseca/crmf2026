//go:build integration

package salesingest

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func tenantFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("CRMF_DEVICE_TEST") != "1" {
		t.Skip("disposable PostgreSQL harness only")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, "user=postgres dbname=crmf_analytics")
	if e != nil {
		t.Fatal(e)
	}
	var name string
	if e = admin.QueryRow(ctx, "SHOW cluster_name").Scan(&name); e != nil || name != "crmf-device-fixture-v1" {
		admin.Close()
		t.Fatal("not the disposable fixture")
	}
	schema := "t_ingest_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		admin.Close()
	})
	cfg, e := pgxpool.ParseConfig("user=postgres dbname=crmf_analytics")
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(p.Close)
	for _, path := range []string{"tenant/00002_dash_read_model.sql", "tenant/00003_sales_ingestion.sql"} {
		data, e := migrations.Files.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		sql := strings.Split(string(data), "-- +goose Down")[0]
		if _, e = p.Exec(ctx, sql, pgx.QueryExecModeSimpleProtocol); e != nil {
			t.Fatal(e)
		}
	}
	return p
}
func TestImportParquetIntoExistingReadModel(t *testing.T) {
	p := tenantFixture(t)
	ctx := context.Background()
	store, batch := uuid.New(), uuid.New()
	outside := sourceRow("3")
	outside.Operation = text("1")
	outside.Net = nil
	a, b := wire(t, []rawsales.Row{sourceRow("1"), sourceRow("2"), outside})
	d, e := Decode(ctx, 4, a, b)
	if e != nil {
		t.Fatal(e)
	}
	r, e := Import(ctx, p, store, batch, d)
	if e != nil {
		t.Fatal(e)
	}
	if r.SoldRows != 2 || r.UnmappedRows != 1 {
		t.Fatal(r)
	}
	var count int
	var net string
	if e = p.QueryRow(ctx, "SELECT count(*),sum(net_amount)::text FROM fact_sale_item WHERE store_id=$1", store).Scan(&count, &net); e != nil || count != 2 || net != "36.0000" {
		t.Fatalf("count=%d net=%s error=%v", count, net, e)
	}
	var coupons int64
	if e = p.QueryRow(ctx, "SELECT net_amount::text,coupons FROM agg_store_day WHERE store_id=$1", store).Scan(&net, &coupons); e != nil || net != "36.0000" || coupons != 1 {
		t.Fatalf("net=%s coupons=%d error=%v", net, coupons, e)
	}
	var raw []byte
	var coverage int
	if e = p.QueryRow(ctx, "SELECT raw_rows FROM ingested_sales_batches WHERE batch_id=$1", batch).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var rows []map[string]any
	if e = json.Unmarshal(raw, &rows); e != nil || len(rows) != 3 || rows[2]["Net"] != nil {
		t.Fatalf("raw NULL/outside row not conserved: %v", e)
	}
	if e = p.QueryRow(ctx, "SELECT count(*) FROM store_day_coverage").Scan(&coverage); e != nil || coverage != 0 {
		t.Fatal("coverage manufactured", e)
	}
	for _, table := range []string{"dim_seller", "agg_store_seller_day", "agg_store_seller_group_day"} {
		if e = p.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != 0 {
			t.Fatal("invented seller/group", e)
		}
	}
	if _, e = Import(ctx, p, store, batch, d); e != nil {
		t.Fatal("same immutable batch query/import duplicated", e)
	}
	if _, e = Import(ctx, p, uuid.New(), batch, d); !errors.Is(e, ErrConflict) {
		t.Fatal("batch rebound", e)
	}
	if _, e = Import(ctx, p, store, uuid.New(), d); !errors.Is(e, ErrConflict) {
		t.Fatal("overlap admitted", e)
	}
	// A second store with the same ERP row references remains isolated.
	if _, e = Import(ctx, p, uuid.New(), uuid.New(), d); e != nil {
		t.Fatal("store isolation", e)
	}
}
func TestImportFailureRollsBackFactsAndReceipt(t *testing.T) {
	p := tenantFixture(t)
	ctx := context.Background()
	a, b := wire(t, []rawsales.Row{sourceRow("1")})
	d, e := Decode(ctx, 4, a, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.Exec(ctx, `ALTER TABLE ingested_sales_batches ADD CONSTRAINT fixture_failure CHECK(false)`); e != nil {
		t.Fatal(e)
	}
	if _, e = Import(ctx, p, uuid.New(), uuid.New(), d); e == nil {
		t.Fatal("injected persistence failure accepted")
	}
	for _, table := range []string{"fact_sale_item", "dim_product", "agg_store_day", "store_dataset_status", "ingested_sales_batches"} {
		var count int
		if e = p.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != 0 {
			t.Fatalf("partial commit in %s: count=%d err=%v", table, count, e)
		}
	}
}
