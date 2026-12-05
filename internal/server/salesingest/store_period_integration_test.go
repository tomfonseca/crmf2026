//go:build integration

package salesingest

import (
	"context"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"testing"
)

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
	got, e := app.ReadStorePeriod(ctx, p, store, a.WindowFrom, a.WindowTo)
	if e != nil || len(got) != 1 || got[0].Coverage != "partial" || got[0].Net == nil || *got[0].Net != decoded.Report().Summary.Stores[0].Net || got[0].Coupons == nil || *got[0].Coupons != "1" {
		t.Fatalf("aggregate readback: %+v, %v", got, e)
	}
	for _, other := range []uuid.UUID{uuid.New(), batch} {
		absent, e := app.ReadStorePeriod(ctx, p, other, a.WindowFrom, a.WindowTo)
		if e != nil || len(absent) != 1 || absent[0].Coverage != "none" || absent[0].Net != nil {
			t.Fatal("wrong store read", e)
		}
	}
}
