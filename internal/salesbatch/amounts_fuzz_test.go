package salesbatch_test

import (
	"fmt"
	"testing"

	"github.com/crmf/crmf/internal/salesbatch"
)

func scaledText(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	return fmt.Sprintf("%s%d.%04d", sign, n/10000, n%10000)
}
func FuzzDeriveAmountsAgreesWithIndependentScaledIntegerOracle(f *testing.F) {
	for _, s := range [][3]int32{{0, 0, 0}, {10000, 10000, 10000}, {1, 1, 0}, {30000, 3333, 9999}, {-1, 9999, 0}, {1000000, -1000000, 1000000}} {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, a, b, c int32) {
		// Safe independent int64 domain; implementation uses rational arithmetic.
		q, p, n := int64(a)%1000001, int64(b)%1000001, int64(c)%1000001
		got, e := salesbatch.DeriveAmounts(salesbatch.AmountInputs{Quantity: scaledText(q), UnitListPrice: scaledText(p), Net: scaledText(n)})
		product := q * p
		if product%10000 != 0 {
			if e != salesbatch.ErrAmounts || got != (salesbatch.Amounts{}) {
				t.Fatal("inexact product rounded or partial")
			}
			return
		}
		gross := product / 10000
		want := salesbatch.Amounts{Quantity: scaledText(q), Gross: scaledText(gross), Discount: scaledText(gross - n), Net: scaledText(n)}
		if e != nil || got != want {
			t.Fatal("rational arithmetic differs from independent bounded integer oracle", got, e)
		}
	})
}
