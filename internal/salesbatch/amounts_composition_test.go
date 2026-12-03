package salesbatch_test

import (
	"testing"
	"time"

	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/storetime"
)

// Test-only composition of existing public libraries. This is NOT a production
// ERP mapper, identity/schema validation, ingestion E2E or authorization proof.
func syntheticMappedItem(t *testing.T, key, rawTime string, in salesbatch.AmountInputs) salesbatch.Item {
	t.Helper()
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	when, e := p.Resolve(rawTime)
	if e != nil {
		t.Fatal(e)
	}
	amounts, e := salesbatch.DeriveAmounts(in)
	if e != nil {
		t.Fatal(e)
	}
	return salesbatch.Item{RowKey: key, SaleKey: "synthetic-shared-coupon", ProductID: "synthetic-product", Day: when.BusinessDate, SoldAt: when.UTC.Format(time.RFC3339), Quantity: amounts.Quantity, Gross: amounts.Gross, Discount: amounts.Discount, Net: amounts.Net, Status: "sold"}
}
func TestAmountsTimeAndSummaryComposeWithoutChangingBusinessDateOrUnknownCost(t *testing.T) {
	a := syntheticMappedItem(t, "synthetic-a", "2026-04-30 23:59:59", salesbatch.AmountInputs{Quantity: "2", UnitListPrice: "5.25", Net: "9.50"})
	b := syntheticMappedItem(t, "synthetic-b", "2026-04-30 20:00:00", salesbatch.AmountInputs{Quantity: "1", UnitListPrice: "0", Net: "-0.09"})
	got, e := salesbatch.Summarize([]salesbatch.Item{a, b})
	if e != nil || len(got.Stores) != 1 {
		t.Fatal("composition failed", got, e)
	}
	s := got.Stores[0]
	if got.InputRows != 2 || got.SoldRows != 2 || s.Day != "2026-04-30" || s.Quantity != "3.0000" || s.Gross != "10.5000" || s.Discount != "1.0900" || s.Net != "9.4100" || s.Coupons != 1 || s.LastSaleAt.Format(time.RFC3339) != "2026-05-01T02:59:59Z" || s.Cost != nil || s.CostStatus != "unvalidated" {
		t.Fatal("date/exact sums/coupon/unknown cost lost", s)
	}
	if len(got.Sellers) != 1 || got.Sellers[0].Seller != nil || len(got.Groups) != 1 || got.Groups[0].Group != nil {
		t.Fatal("unknown identities synthesized")
	}
}

func TestCanonicalInstantEnvelopeIsAbsoluteAndRemainsBounded(t *testing.T) {
	for _, tt := range []struct {
		sold  string
		valid bool
	}{
		{"1999-12-31T10:00:00Z", true},
		{"2000-01-01T00:00:00+14:00", true},
		{"2101-01-01T02:59:59Z", true},
		{"2101-01-02T00:00:00+14:00", true},
		{"1999-12-30T23:59:59Z", false},
		{"1999-12-31T00:00:00+01:00", false},
		{"2101-01-02T00:00:00Z", false},
	} {
		r := item()
		r.SoldAt = tt.sold
		got, e := salesbatch.Summarize([]salesbatch.Item{r})
		if tt.valid {
			if e != nil || len(got.Stores) != 1 {
				t.Fatal("valid instant envelope rejected", e)
			}
		} else if e != salesbatch.ErrInvalid || got.InputRows != 0 || got.Stores != nil {
			t.Fatal("out-of-envelope absolute instant admitted/partial", e)
		}
	}
}

func TestLocalMaximumYearCanHaveUTCInFollowingYear(t *testing.T) {
	r := syntheticMappedItem(t, "synthetic-last-day", "2100-12-31 23:59:59", salesbatch.AmountInputs{Quantity: "1", UnitListPrice: "1", Net: "1"})
	got, e := salesbatch.Summarize([]salesbatch.Item{r})
	if e != nil || len(got.Stores) != 1 || got.Stores[0].Day != "2100-12-31" || got.Stores[0].LastSaleAt.Format(time.RFC3339) != "2101-01-01T02:59:59Z" {
		t.Fatal("valid source civil year rejected by UTC year", got, e)
	}
}
