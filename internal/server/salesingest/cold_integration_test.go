//go:build integration

package salesingest

import (
	"context"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/rawbatch"
	tenantdb "github.com/crmf/crmf/internal/server/db/tenant"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
	"testing"
	"time"
)

func coldParts(t *testing.T, store uuid.UUID, rows ...rawsales.Row) []rawreceive.ColdPart {
	t.Helper()
	a, b := wire(t, rows)
	a.Version = 3
	a.Mode = "snapshot"
	id, _ := uuid.NewV7()
	a.Generation = id.String()
	a.Part = 1
	a.Parts = 1
	a.DayRows = int64(len(rows))
	sum := rawsales.Sum(rows)
	a.DayChecksum = batchmeta.DayChecksum{Count: sum.Count, Sum: sum.Sum, Xor: sum.Xor}
	return []rawreceive.ColdPart{{Reference: rawbatch.Reference{TenantID: uuid.New(), StoreID: store, DeviceID: uuid.New(), BatchID: uuid.New()}, Announcement: a, Data: b}}
}
func TestColdAtomicReplacementAndBoundary(t *testing.T) {
	p := tenantFixture(t)
	ctx := context.Background()
	for _, path := range []string{"tenant/00004_source_sale_rows.sql", "tenant/00005_cold_history.sql"} {
		data, e := migrations.Files.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, strings.Split(string(data), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); e != nil {
			t.Fatal(e)
		}
	}
	var e error
	store := uuid.New()
	apply(t, p, store, sourceRow("1"), sourceRow("2"))
	parts := coldParts(t, store, sourceRow("3"))
	run := func(parts []rawreceive.ColdPart, today string, hot ...uuid.UUID) rawreceive.ColdReceipt {
		t.Helper()
		out, e := applyCold(ctx, p, 4, parts, today, hot)
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	blocker, e := p.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = blocker.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, store.String()); e != nil {
		t.Fatal(e)
	}
	if out := run(parts, "2026-04-03"); out.State != "pending" {
		t.Fatal("cold waited on hot lock", out)
	}
	_ = blocker.Rollback(ctx)
	before := snapshot(t, p)
	if out := run(parts, "2026-04-02"); out.Reason != "day_still_hot" {
		t.Fatal(out)
	}
	if out := run(parts, "2026-04-03", uuid.New()); out.Reason != "day_still_hot" {
		t.Fatal(out)
	}
	malformed := sourceRow("987")
	malformed.Product = text("not-a-product")
	if out := run(coldParts(t, store, sourceRow("3"), malformed), "2026-04-03"); out.Reason != "invalid" || out.Validation == nil || out.Validation.Code != "canonical_int32" || out.Validation.Field != "produto_id" || out.Validation.Part != 1 || out.Validation.Row != 2 {
		t.Fatalf("lost validation position: %+v", out)
	}
	if snapshot(t, p) != before {
		t.Fatal("invalid part changed facts")
	}
	bad := append([]rawreceive.ColdPart(nil), parts...)
	bad[0].Announcement.DayChecksum.Sum++
	if out := run(bad, "2026-04-03"); out.Reason != "checksum_mismatch" {
		t.Fatal(out)
	}
	if snapshot(t, p) != before {
		t.Fatal("rejected generation touched facts")
	}
	if _, e = p.Exec(ctx, `ALTER TABLE cold_applied_days ADD CONSTRAINT cold_fixture_failure CHECK(false)`); e != nil {
		t.Fatal(e)
	}
	if _, e = applyCold(ctx, p, 4, parts, "2026-04-03", nil); e == nil || snapshot(t, p) != before || countRows(t, p, "cold_day_archives") != 0 {
		t.Fatal("failed atomic replacement leaked", e)
	}
	if _, e = p.Exec(ctx, `ALTER TABLE cold_applied_days DROP CONSTRAINT cold_fixture_failure`); e != nil {
		t.Fatal(e)
	}
	if out := run(parts, "2026-04-03"); out.State != "applied" {
		t.Fatal(out)
	}
	assertDay(t, p, store, "2026-04-01", "18.0000", 1)
	var visible bool
	if e = p.QueryRow(ctx, `SELECT a.data_as_of>=c.processed_at FROM agg_store_day a JOIN store_day_coverage c USING(store_id,business_date) WHERE store_id=$1`, store).Scan(&visible); e != nil || !visible {
		t.Fatal("Dash hides covered aggregate", visible, e)
	}
	if countRows(t, p, "source_sale_rows") != 1 || countRows(t, p, "cold_day_archives") != 1 {
		t.Fatal("not a replacement")
	}
	before = snapshot(t, p)
	if out := run(parts, "2026-04-03"); out.State != "applied" || snapshot(t, p) != before {
		t.Fatal("replay changed state", out)
	}
	empty := coldParts(t, store)
	if out := run(empty, "2026-04-03"); out.State != "applied" {
		t.Fatal(out)
	}
	if countRows(t, p, "fact_sale_item") != 0 || countRows(t, p, "agg_store_day") != 0 {
		t.Fatal("empty snapshot did not clear day")
	}
	if out := run(parts, "2026-04-03"); out.Reason != "superseded" {
		t.Fatal(out)
	}
	var count int64
	var status string
	if e = p.QueryRow(ctx, `SELECT source_row_count,status FROM store_day_coverage WHERE store_id=$1`, store).Scan(&count, &status); e != nil || count != 0 || status != "complete" {
		t.Fatal(count, status, e)
	}
	// The summary query must count an applied empty day as 24 covered hours,
	// even when there is no sales aggregate. Exercise the generated SQL in PG.
	progress, e := tenantdb.New(p).ColdHistoryProgress(ctx, tenantdb.ColdHistoryProgressParams{
		StoreIds:   []pgtype.UUID{{Bytes: store, Valid: true}},
		PeriodFrom: pgtype.Timestamptz{Time: time.Date(2026, 4, 1, 3, 0, 0, 0, time.UTC), Valid: true},
		PeriodTo:   pgtype.Timestamptz{Time: time.Date(2026, 5, 1, 3, 0, 0, 0, time.UTC), Valid: true},
	})
	if e != nil || len(progress) != 1 {
		t.Fatal("history coverage query", progress, e)
	}
	if progress[0].Percent != 3 || progress[0].MonthsDone != 0 {
		t.Fatal("empty day coverage lost", progress)
	}
	var retained bool
	if e = p.QueryRow(ctx, `SELECT bool_and(retained_until>statement_timestamp()+interval '6 days 23 hours') FROM cold_day_archives`).Scan(&retained); e != nil || !retained {
		t.Fatal(retained, e)
	}
}
