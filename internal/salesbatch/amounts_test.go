package salesbatch_test

import (
	"testing"

	"github.com/crmf/crmf/internal/salesbatch"
)

func TestDeriveAmountsExactPriceQuantityAndNet(t *testing.T) {
	got, e := salesbatch.DeriveAmounts(salesbatch.AmountInputs{Quantity: "3.000", UnitListPrice: "0.10", Net: "0.20"})
	want := salesbatch.Amounts{Quantity: "3.0000", Gross: "0.3000", Discount: "0.1000", Net: "0.2000"}
	if e != nil || got != want {
		t.Fatal("exact item arithmetic", got, e)
	}
}
