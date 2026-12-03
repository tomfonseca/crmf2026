package salesbatch_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/crmf/crmf/internal/salesbatch"
)

func TestSummarizeExactAmountsAndNonAdditiveCoupons(t *testing.T) {
	a, b, g := "synthetic-seller-a", "synthetic-seller-b", "synthetic-group"
	rows := []salesbatch.Item{
		{RowKey: "synthetic-row-a", SaleKey: "synthetic-receipt", ProductID: "synthetic-product", Seller: &a, Group: &g, Day: "2026-01-02", SoldAt: "2026-01-02T12:00:00Z", Quantity: "1", Gross: "0.3", Discount: "0.1", Net: "0.2", Status: "sold"},
		{RowKey: "synthetic-row-b", SaleKey: "synthetic-receipt", ProductID: "synthetic-product", Seller: &b, Group: &g, Day: "2026-01-02", SoldAt: "2026-01-02T12:00:00Z", Quantity: "2", Gross: "0.2", Discount: "0", Net: "0.2", Status: "sold"},
	}
	got, err := salesbatch.Summarize(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Stores) != 1 || got.Stores[0].Net != "0.4000" || got.Stores[0].Coupons != 1 || got.Stores[0].Quantity != "3.0000" {
		t.Fatalf("store aggregate: %+v", got)
	}
	if len(got.Sellers) != 2 || got.Sellers[0].Coupons != 1 || got.Sellers[1].Coupons != 1 {
		t.Fatalf("seller coupons must not be added to form store coupons: %+v", got.Sellers)
	}
	if len(got.Groups) != 2 {
		t.Fatalf("group grain: %+v", got.Groups)
	}
}

func item() salesbatch.Item {
	return salesbatch.Item{RowKey: "synthetic-row", SaleKey: "synthetic-receipt", ProductID: "synthetic-product", Day: "2026-01-02", SoldAt: "2026-01-02T12:00:00-03:00", Quantity: "1", Gross: "-0.09", Discount: "0", Net: "-0.09", Status: "sold"}
}
func TestNegativeUnknownIdentityAndAbsence(t *testing.T) {
	got, err := salesbatch.Summarize([]salesbatch.Item{item()})
	if err != nil {
		t.Fatal(err)
	}
	if got.Stores[0].Net != "-0.0900" || got.Sellers[0].Seller != nil || got.Groups[0].Group != nil || got.Stores[0].Cost != nil || got.Stores[0].CostStatus != "unvalidated" {
		t.Fatalf("unknowns/negative value lost: %+v", got)
	}
	if got.Stores[0].LastSaleAt.Format("15:04Z07:00") != "15:00Z" {
		t.Fatal("canonical timestamp is not UTC")
	}
	empty, err := salesbatch.Summarize(nil)
	if err != nil || len(empty.Stores) != 0 {
		t.Fatalf("absence became a known zero: %+v %v", empty, err)
	}
	for _, status := range []string{"cancelled", "returned"} {
		r := item()
		r.Status = status
		got, err = salesbatch.Summarize([]salesbatch.Item{r})
		if err != nil || got.SoldRows != 0 || len(got.Stores) != 0 {
			t.Fatalf("%s counted as sold: %+v %v", status, got, err)
		}
	}
}
func TestRejectMalformedCanonicalRowsWithoutEchoingValues(t *testing.T) {
	tests := map[string]func(*salesbatch.Item){
		"float exponent":     func(r *salesbatch.Item) { r.Net = "1e1" },
		"NaN":                func(r *salesbatch.Item) { r.Quantity = "NaN" },
		"rounding":           func(r *salesbatch.Item) { r.Quantity = "0.00001" },
		"overflow":           func(r *salesbatch.Item) { r.Quantity = "10000000000" },
		"leading zero":       func(r *salesbatch.Item) { r.Quantity = "01" },
		"equation":           func(r *salesbatch.Item) { r.Net = "0" },
		"invalid date":       func(r *salesbatch.Item) { r.Day = "2026-02-30" },
		"unbounded year":     func(r *salesbatch.Item) { r.Day = "1999-01-01" },
		"missing timezone":   func(r *salesbatch.Item) { r.SoldAt = "2026-01-02T12:00:00" },
		"unknown status":     func(r *salesbatch.Item) { r.Status = "guessed" },
		"empty key":          func(r *salesbatch.Item) { r.RowKey = " " },
		"control key":        func(r *salesbatch.Item) { r.SaleKey = "private\nvalue" },
		"invalid unicode":    func(r *salesbatch.Item) { r.ProductID = string([]byte{0xff}) },
		"empty known seller": func(r *salesbatch.Item) { v := ""; r.Seller = &v },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			r := item()
			change(&r)
			got, err := salesbatch.Summarize([]salesbatch.Item{r})
			if !errors.Is(err, salesbatch.ErrInvalid) || !reflect.DeepEqual(got, salesbatch.Summary{}) {
				t.Fatalf("must fail atomically with a sanitized error: %+v %v", got, err)
			}
		})
	}
	r := item()
	if _, err := salesbatch.Summarize([]salesbatch.Item{r, r}); !errors.Is(err, salesbatch.ErrInvalid) {
		t.Fatal("duplicate stable key accepted")
	}
	if _, err := salesbatch.Summarize(make([]salesbatch.Item, salesbatch.MaxItems+1)); !errors.Is(err, salesbatch.ErrInvalid) {
		t.Fatal("unbounded chunk accepted")
	}
}
func TestOrderIndependenceAndAggregateOverflow(t *testing.T) {
	a, b := item(), item()
	b.RowKey = "synthetic-other"
	b.SaleKey = "synthetic-second"
	b.Day = "2026-01-03"
	x, err := salesbatch.Summarize([]salesbatch.Item{a, b})
	if err != nil {
		t.Fatal(err)
	}
	y, err := salesbatch.Summarize([]salesbatch.Item{b, a})
	if err != nil || !reflect.DeepEqual(x, y) {
		t.Fatal("non-deterministic aggregation", err)
	}
	a.Net = "9999999999.9999"
	a.Gross = a.Net
	b = a
	b.RowKey = "synthetic-other"
	if _, err = salesbatch.Summarize([]salesbatch.Item{a, b}); !errors.Is(err, salesbatch.ErrInvalid) {
		t.Fatal("aggregate overflow would be rounded/stored")
	}
}
func TestGroupDoesNotEnforceUnstoredGrossSubtotal(t *testing.T) {
	rows := make([]salesbatch.Item, 4)
	groups := []string{"synthetic-a", "synthetic-a", "synthetic-b", "synthetic-b"}
	keys := []string{"a", "b", "c", "d"}
	for i := range rows {
		r := item()
		r.RowKey = keys[i]
		r.Group = &groups[i]
		r.Quantity = "0"
		r.Gross = "9999999999.9999"
		if i > 1 {
			r.Gross = "-9999999999.9999"
		}
		r.Discount = r.Gross
		r.Net = "0"
		rows[i] = r
	}
	got, err := salesbatch.Summarize(rows)
	if err != nil || len(got.Groups) != 2 || got.Stores[0].Gross != "0.0000" {
		t.Fatalf("group has only persisted net/quantity, not gross: %+v %v", got, err)
	}
}
