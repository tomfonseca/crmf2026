//go:build integration

package integration

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/migrations"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestDashboardMigrationFromBaseline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, tenancyAnalytics)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	schema := "dash_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err = conn.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, cleanupErr := conn.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE"); cleanupErr != nil {
			t.Error(cleanupErr)
		}
	}()
	cfg := conn.Config().Copy()
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	db.SetMaxOpenConns(1)
	files, err := fs.Sub(migrations.Files, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "CREATE TABLE preserved_fixture(value text); INSERT INTO preserved_fixture VALUES('synthetic-preserved')"); err != nil {
		t.Fatal(err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	// Tenant migrations are numbered 00001..N without gaps; expect the latest.
	sources, err := fs.Glob(files, "*.sql")
	if err != nil || len(sources) == 0 {
		t.Fatalf("tenant migrations not found: %v", err)
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil || version != int64(len(sources)) {
		t.Fatalf("upgrade version=%d err=%v", version, err)
	}
	var value string
	if err = db.QueryRowContext(ctx, "SELECT value FROM preserved_fixture").Scan(&value); err != nil || value != "synthetic-preserved" {
		t.Fatalf("upgrade lost existing fixture: %q %v", value, err)
	}
	if applied, err := provider.Up(ctx); err != nil || len(applied) != 0 {
		t.Fatalf("migration is not idempotent: %v %v", applied, err)
	}
}

// Called with the two disposable, truly restricted tenants of the provisioning
// test. It never inserts sales into an operator or partner schema.
func assertDashboardReadModel(t *testing.T, ctx context.Context, a, b *pgxpool.Pool, foreignSchema string) {
	t.Helper()
	tables := []string{"dim_product_group", "dim_product", "dim_seller", "fact_sale_item", "store_day_coverage", "store_dataset_status", "agg_store_day", "agg_store_seller_day", "agg_store_seller_group_day", "store_targets", "seller_targets", "seller_group_targets"}
	for _, pool := range []*pgxpool.Pool{a, b} {
		for _, table := range tables {
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count != 0 {
				t.Fatalf("dashboard table must exist and start empty: %s count=%d err=%v", table, count, err)
			}
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := a.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	rejected := func(code, query string, args ...any) {
		t.Helper()
		_, err := a.Exec(ctx, query, args...)
		var problem *pgconn.PgError
		if !errors.As(err, &problem) || problem.Code != code {
			t.Fatalf("expected SQLSTATE %s, got %v", code, err)
		}
	}
	for _, table := range tables {
		rejected("42501", "SELECT * FROM "+pgx.Identifier{foreignSchema, table}.Sanitize()+" LIMIT 0")
	}
	store, other, batch, actor := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO dim_product_group(store_id,group_key,label) VALUES($1,'group','Synthetic group')", store)
	exec("INSERT INTO dim_seller(store_id,seller_code) VALUES($1,'seller')", store)
	var product int64
	if err := a.QueryRow(ctx, "INSERT INTO dim_product(store_id,source_product_id,group_key) VALUES($1,'product','group') RETURNING product_key", store).Scan(&product); err != nil {
		t.Fatal(err)
	}
	rejected("23503", "INSERT INTO dim_product(store_id,source_product_id,group_key) VALUES($1,'product','group')", other)
	fact := `INSERT INTO fact_sale_item(store_id,source_row_key,source_sale_key,business_date,sold_at,product_key,seller_code,quantity,gross_amount,discount_amount,net_amount,status,source_batch_id) VALUES($1,'item','receipt','2026-01-01','2026-01-01T12:00:00Z',$2,'seller',1,-1.25,0,-1.25,'sold',$3)`
	exec(fact, store, product, batch)
	rejected("23505", fact, store, product, batch)
	rejected("23503", fact, other, product, batch)
	var net string
	var missingCost bool
	if err := a.QueryRow(ctx, "SELECT net_amount::text,cost_amount IS NULL FROM fact_sale_item WHERE store_id=$1", store).Scan(&net, &missingCost); err != nil || net != "-1.2500" || !missingCost {
		t.Fatalf("negative sale/unknown cost lost: %q %v %v", net, missingCost, err)
	}
	// A date correction updates the same source item instead of creating a second.
	exec("UPDATE fact_sale_item SET business_date='2026-01-02' WHERE store_id=$1 AND source_row_key='item'", store)
	exec(`INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id) VALUES($1,'2026-01-03','2026-01-03T00:00:00Z','2026-01-04T00:00:00Z','complete',0,$2)`, store, batch)
	rejected("23514", `INSERT INTO store_day_coverage(store_id,business_date,coverage_from,coverage_until,status,source_row_count,source_batch_id) VALUES($1,'2026-01-04','2026-01-04T12:00:00Z','2026-01-04T00:00:00Z','complete',0,$2)`, store, batch)
	exec(`INSERT INTO agg_store_day(store_id,business_date,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of) VALUES($1,'2026-01-02',-1.25,0,-1.25,1,1,'2026-01-02T13:00:00Z')`, store)
	rejected("23514", "UPDATE agg_store_day SET cost_amount=0 WHERE store_id=$1", store)
	rejected("23514", "UPDATE agg_store_day SET cost_status='complete' WHERE store_id=$1", store)
	rejected("23514", "UPDATE agg_store_day SET net_amount='NaN' WHERE store_id=$1", store)
	rejected("23514", "UPDATE agg_store_day SET coupons=-1 WHERE store_id=$1", store)
	// An unidentified seller is not an invented ERP code, and NULLs deduplicate.
	aggregate := `INSERT INTO agg_store_seller_day(store_id,business_date,seller_code,gross_amount,discount_amount,net_amount,quantity,coupons,data_as_of) VALUES($1,'2026-01-02',NULL,0,0,0,0,0,'2026-01-02T13:00:00Z')`
	exec(aggregate, store)
	rejected("23505", aggregate, store)
	target := `INSERT INTO store_targets(store_id,target_month,target_amount,updated_by) VALUES($1,'2026-02-01',$2,$3)`
	rejected("23514", target, store, "0", actor)
	rejected("23514", target, store, "NaN", actor)
	rejected("23514", `INSERT INTO store_targets(store_id,target_month,target_amount,updated_by) VALUES($1,'2026-02-02',100,$2)`, store, actor)
	exec(target, store, "100", actor)
	rejected("23505", target, store, "100", actor)
	rejected("23514", `INSERT INTO seller_targets(store_id,seller_code,period_from,period_to,target_amount) VALUES($1,'seller','2026-02-02','2026-02-01',100)`, store)
	var status string
	if err := a.QueryRow(ctx, `INSERT INTO seller_targets(store_id,seller_code,period_from,period_to,target_amount) VALUES($1,'seller','2026-02-01','2026-02-28',100) RETURNING validation_status`, store).Scan(&status); err != nil || status != "unvalidated" {
		t.Fatalf("ERP target defaulted to validated: %q %v", status, err)
	}
}
