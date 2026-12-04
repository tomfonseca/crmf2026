//go:build integration

package salesingest

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyRowsBoundedBatchAndConcurrentOverlap(t *testing.T) {
	p := applyFixture(t)
	// The shared fixture has a 5s lock timeout. A maximum-size transaction can
	// legitimately exceed that on the harness's two CPUs; the competing writer
	// must be allowed to serialize, not fail depending on container scheduling.
	// Keep this override local to this contention test and below the fixture's
	// 20s statement timeout. Production and all other fixtures stay unchanged.
	cfg := p.Config().Copy()
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "15s"
	concurrent, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(concurrent.Close)
	p = concurrent
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	store := uuid.New()
	rows := make([]rawsales.Row, rawsales.MaxRows)
	for i := range rows {
		rows[i] = sourceRow(strconv.Itoa(i + 1))
	}
	if r, err := ApplyRows(context.Background(), p, store, uuid.New(), 4, append(rows, sourceRow("1001"))); err == nil || r != (ApplyReport{}) {
		t.Fatal("oversized batch accepted", r, err)
	}
	type result struct {
		report ApplyReport
		err    error
	}
	done := make(chan result, 2)
	for range 2 {
		go func() {
			r, err := ApplyRows(ctx, p, store, uuid.New(), 4, rows)
			done <- result{r, err}
		}()
	}
	inserted, unchanged := 0, 0
	for range 2 {
		r := <-done
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		inserted += r.report.Inserted
		unchanged += r.report.Unchanged
	}
	if t.Failed() {
		return
	} // Drain both writers before fixture/pool cleanup.
	if inserted != rawsales.MaxRows || unchanged != rawsales.MaxRows {
		t.Fatal(inserted, unchanged)
	}
	if countRows(t, p, "source_sale_row_changes") != rawsales.MaxRows || countRows(t, p, "fact_sale_item") != rawsales.MaxRows {
		t.Fatal("concurrent retry lost or duplicated rows")
	}
	assertDay(t, p, store, "2026-04-01", "18000.0000", 1)
}

func TestSourceSaleRowsMigrationConstraintsAndIrreversibleDown(t *testing.T) {
	p := applyFixture(t)
	ctx := context.Background()
	for _, cells := range []string{`{}`, `[]`, `["a"]`, `[0,null,null,null,null,null,null,null,null,null,null,null]`, `[true,null,null,null,null,null,null,null,null,null,null,null]`} {
		_, err := p.Exec(ctx, `INSERT INTO source_sale_rows(store_id,movement_id,source_filial,cells,version_hash,first_batch_id,last_batch_id) VALUES($1,1,4,$2::jsonb,repeat('a',64),$3,$3)`, uuid.New(), cells, uuid.New())
		if err == nil {
			t.Fatalf("invalid cells accepted: %s", cells)
		}
	}
	if countRows(t, p, "source_sale_rows") != 0 {
		t.Fatal("invalid source committed")
	}
	data, err := migrations.Files.ReadFile("tenant/00004_source_sale_rows.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Exec(ctx, strings.Split(string(data), "-- +goose Down")[1]); err == nil || !strings.Contains(err.Error(), "irreversible") {
		t.Fatal("Down must refuse data loss", err)
	}
}
