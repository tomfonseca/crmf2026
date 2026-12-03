//go:build integration

package salesingest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
)

func deltaDecoded(t *testing.T, rows ...rawsales.Row) Decoded {
	t.Helper()
	a, b := wire(t, rows)
	a.Version = 2
	a.Mode = "delta"
	a.WatermarkTo = 100
	d, e := Decode(context.Background(), 4, a, b)
	if e != nil {
		t.Fatal(e)
	}
	return d
}

func TestDeltaLedgerReplayConflictAndRollback(t *testing.T) {
	p := applyFixture(t)
	ctx := context.Background()
	store, batch := uuid.New(), uuid.New()
	d := deltaDecoded(t, sourceRow("1"))
	original, e := applyDelta(ctx, p, store, batch, d)
	if e != nil {
		t.Fatal(e)
	}
	cancelled := sourceRow("1")
	cancelled.Cancelled = text("S")
	newer := deltaDecoded(t, cancelled)
	if _, e = applyDelta(ctx, p, store, uuid.New(), newer); e != nil {
		t.Fatal(e)
	}
	before := snapshot(t, p)
	replay, e := applyDelta(ctx, p, store, batch, d)
	if e != nil || !reflect.DeepEqual(original, replay) || snapshot(t, p) != before {
		t.Fatal("old batch reapplied", e)
	}
	if _, e = applyDelta(ctx, p, store, batch, newer); !errors.Is(e, ErrConflict) {
		t.Fatal("same batch different sha", e)
	}
	if snapshot(t, p) != before {
		t.Fatal("conflict mutated rows")
	}
	// Fail at ledger insertion, AFTER row application, on this owned schema only.
	c, e := p.Acquire(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Exec(ctx, `RESET ROLE; ALTER TABLE ingested_sales_batches ADD CONSTRAINT injected_failure CHECK(false) NOT VALID`); e != nil {
		c.Release()
		t.Fatal(e)
	}
	c.Release()
	if _, e = applyDelta(ctx, p, store, uuid.New(), deltaDecoded(t, sourceRow("2"))); e == nil {
		t.Fatal("ledger failure ignored")
	}
	if snapshot(t, p) != before || countRows(t, p, "ingested_sales_batches") != 2 {
		t.Fatal("partial delta commit")
	}
}
