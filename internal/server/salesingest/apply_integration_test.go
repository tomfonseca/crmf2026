//go:build integration

package salesingest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exercise migration default ACL handling with a non-owner application role.
// Existing Import tests and their fixture remain untouched.
func applyFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p := tenantFixture(t)
	ctx := context.Background()
	var schema string
	if err := p.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := "e06_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	ident := pgx.Identifier{role}.Sanitize()
	sc := pgx.Identifier{schema}.Sanitize()
	for _, sql := range []string{
		`CREATE ROLE ` + ident + ` NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE`,
		`GRANT USAGE ON SCHEMA ` + sc + ` TO ` + ident,
		`GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA ` + sc + ` TO ` + ident,
		`GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA ` + sc + ` TO ` + ident,
		`ALTER DEFAULT PRIVILEGES IN SCHEMA ` + sc + ` GRANT SELECT,INSERT,UPDATE,DELETE ON TABLES TO ` + ident,
		`ALTER DEFAULT PRIVILEGES IN SCHEMA ` + sc + ` GRANT USAGE,SELECT ON SEQUENCES TO ` + ident,
	} {
		if _, err := p.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = p.Exec(context.Background(), `DROP OWNED BY `+ident)
		_, _ = p.Exec(context.Background(), `DROP ROLE `+ident)
	})
	data, err := migrations.Files.ReadFile("tenant/00004_source_sale_rows.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Exec(ctx, strings.Split(string(data), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatal(err)
	}
	cfg := p.Config().Copy()
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error { _, err := c.Exec(ctx, `SET ROLE `+ident); return err }
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app
}

func apply(t *testing.T, p *pgxpool.Pool, store uuid.UUID, rows ...rawsales.Row) ApplyReport {
	t.Helper()
	r, err := ApplyRows(context.Background(), p, store, uuid.New(), 4, rows)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func countRows(t *testing.T, p *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	if err := p.QueryRow(context.Background(), `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertDay(t *testing.T, p *pgxpool.Pool, store uuid.UUID, day, net string, coupons int) {
	t.Helper()
	var gotNet, status string
	var gotCoupons int
	err := p.QueryRow(context.Background(), `SELECT net_amount::text,coupons,cost_status FROM agg_store_day WHERE store_id=$1 AND business_date=$2::date`, store, day).Scan(&gotNet, &gotCoupons, &status)
	if err != nil || gotNet != net || gotCoupons != coupons || status != "unvalidated" {
		t.Fatalf("day=%s net=%s coupons=%d status=%s err=%v", day, gotNet, gotCoupons, status, err)
	}
}

func snapshot(t *testing.T, p *pgxpool.Pool) string {
	t.Helper()
	var state string
	// Include timestamps and provenance: an unchanged retry must not touch them.
	err := p.QueryRow(context.Background(), `SELECT jsonb_build_array(
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY movement_id) FROM source_sale_rows r),
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM source_sale_row_changes r),
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY source_row_key) FROM fact_sale_item r),
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY business_date) FROM agg_store_day r),
 (SELECT jsonb_agg(to_jsonb(r)) FROM store_dataset_status r),
 (SELECT jsonb_agg(to_jsonb(r) ORDER BY product_key) FROM dim_product r))::text`).Scan(&state)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestApplyRowsRepeatedBatchIsNoOp(t *testing.T) {
	p := applyFixture(t)
	store, batch := uuid.New(), uuid.New()
	ctx := context.Background()
	rows := []rawsales.Row{sourceRow("1"), sourceRow("2")}
	r, err := ApplyRows(ctx, p, store, batch, 4, rows)
	if err != nil || r != (ApplyReport{Received: 2, Inserted: 2, DaysReprojected: 1}) {
		t.Fatal(r, err)
	}
	before := snapshot(t, p)
	for i := 1; i < 10; i++ {
		if i%2 == 0 {
			batch = uuid.New()
		}
		r, err = ApplyRows(ctx, p, store, batch, 4, rows)
		if err != nil || r != (ApplyReport{Received: 2, Unchanged: 2}) {
			t.Fatal(r, err)
		}
		if snapshot(t, p) != before {
			t.Fatal("unchanged replay changed persistent state")
		}
	}
	assertDay(t, p, store, "2026-04-01", "36.0000", 1)
	var gross, discount, quantity, last string
	if err = p.QueryRow(ctx, `SELECT gross_amount::text,discount_amount::text,quantity::text,to_char(last_sale_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS') FROM agg_store_day`).Scan(&gross, &discount, &quantity, &last); err != nil || gross != "40.0000" || discount != "4.0000" || quantity != "4.0000" || last != "2026-04-01 15:00:00" {
		t.Fatal(gross, discount, quantity, last, err)
	}
	if countRows(t, p, "store_day_coverage") != 0 {
		t.Fatal("manufactured coverage")
	}
}

func TestApplyRowsOverlapOrderAndStoreIsolation(t *testing.T) {
	p := applyFixture(t)
	a, b := uuid.New(), uuid.New()
	batches := [][]rawsales.Row{{sourceRow("1"), sourceRow("2")}, {sourceRow("2"), sourceRow("3")}}
	apply(t, p, a, batches[0]...)
	apply(t, p, a, batches[1]...)
	apply(t, p, b, batches[1]...)
	apply(t, p, b, batches[0]...)
	for _, store := range []uuid.UUID{a, b} {
		assertDay(t, p, store, "2026-04-01", "54.0000", 1)
		var hashes string
		if err := p.QueryRow(context.Background(), `SELECT string_agg(version_hash,',' ORDER BY movement_id) FROM source_sale_rows WHERE store_id=$1`, store).Scan(&hashes); err != nil {
			t.Fatal(err)
		}
		want := rawsales.VersionHash(sourceRow("1")) + "," + rawsales.VersionHash(sourceRow("2")) + "," + rawsales.VersionHash(sourceRow("3"))
		if hashes != want {
			t.Fatal(hashes)
		}
	}
	if countRows(t, p, "fact_sale_item") != 6 || countRows(t, p, "source_sale_row_changes") != 6 {
		t.Fatal("overlap duplicated or lost rows")
	}
}

func TestApplyRowsCancellationRestorationAndDayMove(t *testing.T) {
	p := applyFixture(t)
	store := uuid.New()
	ctx := context.Background()
	apply(t, p, store, sourceRow("1"), sourceRow("2"))
	row := sourceRow("1")
	row.Cancelled = text("S")
	if r := apply(t, p, store, row); r.Updated != 1 || r.DaysReprojected != 1 {
		t.Fatal(r)
	}
	assertDay(t, p, store, "2026-04-01", "18.0000", 1)
	if countRows(t, p, "fact_sale_item") != 1 {
		t.Fatal("cancelled fact remains")
	}
	apply(t, p, store, sourceRow("1"))
	assertDay(t, p, store, "2026-04-01", "36.0000", 1)
	row = sourceRow("1")
	row.LocalTime = text("2026-04-02 13:00:00")
	row.Coupon = text("456")
	row.Product = text("10")
	if r := apply(t, p, store, row); r.Updated != 1 || r.DaysReprojected != 2 {
		t.Fatal(r)
	}
	assertDay(t, p, store, "2026-04-01", "18.0000", 1)
	assertDay(t, p, store, "2026-04-02", "18.0000", 1)
	row.Cancelled = text("S")
	apply(t, p, store, row)
	if countRows(t, p, "agg_store_day") != 1 {
		t.Fatal("empty day retained")
	}
	row = sourceRow("2")
	row.Cancelled = text("S")
	apply(t, p, store, row)
	if countRows(t, p, "agg_store_day") != 0 || countRows(t, p, "fact_sale_item") != 0 {
		t.Fatal("empty store retained")
	}
	var first, last uuid.UUID
	var cells []byte
	var oldHash, newHash string
	if err := p.QueryRow(ctx, `SELECT first_batch_id,last_batch_id,cells FROM source_sale_rows WHERE movement_id=1`).Scan(&first, &last, &cells); err != nil || first == last {
		t.Fatal("first/last provenance lost", err)
	}
	var raw [12]*string
	if err := json.Unmarshal(cells, &raw); err != nil || raw[10] == nil || *raw[10] != "S" {
		t.Fatal("raw cells lost", err)
	}
	if err := p.QueryRow(ctx, `SELECT old_hash,new_hash FROM source_sale_row_changes WHERE movement_id=1 ORDER BY id DESC LIMIT 1`).Scan(&oldHash, &newHash); err != nil || oldHash == newHash {
		t.Fatal("history lost", err)
	}
}

func TestApplyRowsValidationAndPersistenceRollback(t *testing.T) {
	p := applyFixture(t)
	store := uuid.New()
	ctx := context.Background()
	cases := map[string][]rawsales.Row{"duplicate": {sourceRow("1"), sourceRow("1")}}
	for name, value := range map[string]string{"wrong filial": "5", "noncanonical": "01", "overflow": "9223372036854775808"} {
		row := sourceRow("2")
		if name == "wrong filial" {
			row.Filial = text(value)
		} else {
			row.Movement = text(value)
		}
		cases[name] = []rawsales.Row{sourceRow("1"), row}
	}
	for name, rows := range cases {
		t.Run(name, func(t *testing.T) {
			r, err := ApplyRows(ctx, p, store, uuid.New(), 4, rows)
			if !errors.Is(err, ErrBatch) || r != (ApplyReport{}) {
				t.Fatal(r, err)
			}
			for _, table := range []string{"source_sale_rows", "source_sale_row_changes", "fact_sale_item", "agg_store_day", "store_dataset_status", "dim_product"} {
				if countRows(t, p, table) != 0 {
					t.Fatal("partial validation commit", table)
				}
			}
		})
	}
	// Database failure after source/history/facts writes must also roll back.
	admin, err := pgxpool.NewWithConfig(ctx, p.Config().Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	// RESET ROLE is confined to a single acquired fixture connection.
	c, err := admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	if _, err = c.Exec(ctx, `RESET ROLE; ALTER TABLE agg_store_day ADD CONSTRAINT fixture_failure CHECK(false)`); err != nil {
		t.Fatal(err)
	}
	if r, err := ApplyRows(ctx, p, store, uuid.New(), 4, []rawsales.Row{sourceRow("1")}); err == nil || r != (ApplyReport{}) {
		t.Fatal("injected failure accepted", r, err)
	}
	for _, table := range []string{"source_sale_rows", "source_sale_row_changes", "fact_sale_item", "agg_store_day", "store_dataset_status", "dim_product"} {
		if countRows(t, p, table) != 0 {
			t.Fatal("partial persistence commit", table)
		}
	}
}

func TestApplyRowsHistoryAppendOnly(t *testing.T) {
	p := applyFixture(t)
	apply(t, p, uuid.New(), sourceRow("1"))
	ctx := context.Background()
	for _, priv := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var allowed bool
		if err := p.QueryRow(ctx, `SELECT has_table_privilege(current_user,'source_sale_row_changes',$1)`, priv).Scan(&allowed); err != nil || allowed {
			t.Fatal(priv, allowed, err)
		}
	}
	for _, sql := range []string{`UPDATE source_sale_row_changes SET batch_id=batch_id`, `DELETE FROM source_sale_row_changes`, `TRUNCATE source_sale_row_changes`} {
		if _, err := p.Exec(ctx, sql); err == nil {
			t.Fatal("history mutation accepted", sql)
		}
	}
	if countRows(t, p, "source_sale_row_changes") != 1 {
		t.Fatal("history changed")
	}
}

func TestApplyRowsCorrectsImportedDay(t *testing.T) {
	p := applyFixture(t)
	ctx := context.Background()
	store := uuid.New()
	a, b := wire(t, []rawsales.Row{sourceRow("1"), sourceRow("2")})
	d, err := Decode(ctx, 4, a, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Import(ctx, p, store, uuid.New(), d); err != nil {
		t.Fatal(err)
	}
	// Move an Import-only row: its old date must be recovered from the fact.
	row := sourceRow("1")
	row.LocalTime = text("2026-04-02 12:00:00")
	if r := apply(t, p, store, row); r.Inserted != 1 || r.DaysReprojected != 2 {
		t.Fatal(r)
	}
	assertDay(t, p, store, "2026-04-01", "18.0000", 1)
	assertDay(t, p, store, "2026-04-02", "18.0000", 1)
	row = sourceRow("2")
	row.Cancelled = text("S")
	apply(t, p, store, row)
	if countRows(t, p, "fact_sale_item") != 1 || countRows(t, p, "agg_store_day") != 1 {
		t.Fatal("Import correction duplicated facts/retained empty day")
	}
	if countRows(t, p, "store_day_coverage") != 0 {
		t.Fatal("manufactured coverage")
	}
}
