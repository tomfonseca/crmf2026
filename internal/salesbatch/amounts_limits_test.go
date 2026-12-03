package salesbatch_test

import (
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/salesbatch"
)

func TestDeriveAmountsAllowsOnlyLosslessRescalingAndWideIntermediates(t *testing.T) {
	for _, tt := range []struct {
		in   salesbatch.AmountInputs
		want salesbatch.Amounts
	}{
		{salesbatch.AmountInputs{Quantity: "10000", UnitListPrice: "0.33333", Net: "3333.3"}, salesbatch.Amounts{Quantity: "10000.0000", Gross: "3333.3000", Discount: "0.0000", Net: "3333.3000"}},
		{salesbatch.AmountInputs{Quantity: "1.0000000000", UnitListPrice: "9999999999.9999000000000000", Net: "9999999999.9999000000"}, salesbatch.Amounts{Quantity: "1.0000", Gross: "9999999999.9999", Discount: "0.0000", Net: "9999999999.9999"}},
		{salesbatch.AmountInputs{Quantity: "-2", UnitListPrice: "1.25", Net: "-2"}, salesbatch.Amounts{Quantity: "-2.0000", Gross: "-2.5000", Discount: "-0.5000", Net: "-2.0000"}},
		{salesbatch.AmountInputs{Quantity: "1", UnitListPrice: "0", Net: "-0.09"}, salesbatch.Amounts{Quantity: "1.0000", Gross: "0.0000", Discount: "0.0900", Net: "-0.0900"}},
		{salesbatch.AmountInputs{Quantity: "1", UnitListPrice: "1", Net: "1.5"}, salesbatch.Amounts{Quantity: "1.0000", Gross: "1.0000", Discount: "-0.5000", Net: "1.5000"}},
		{salesbatch.AmountInputs{Quantity: "-0.00000", UnitListPrice: "99999999999999999999999999999999999999", Net: "0.00000000000000000000000000000000000000"}, salesbatch.Amounts{Quantity: "0.0000", Gross: "0.0000", Discount: "0.0000", Net: "0.0000"}},
	} {
		got, e := salesbatch.DeriveAmounts(tt.in)
		if e != nil || got != tt.want {
			t.Fatal("lossless arithmetic/sign/wide intermediate", got, e)
		}
	}
}

func TestDeriveAmountsRefusesRoundingOverflowAndPartialResults(t *testing.T) {
	for _, in := range []salesbatch.AmountInputs{
		{Quantity: "3", UnitListPrice: "0.33333", Net: "0.9999"},
		{Quantity: "0.00001", UnitListPrice: "100000", Net: "1"},
		{Quantity: "1", UnitListPrice: "1", Net: "1.00001"},
		{Quantity: "1", UnitListPrice: "10000000000", Net: "1"},
		{Quantity: "10000000000", UnitListPrice: "0", Net: "0"},
		{Quantity: "1", UnitListPrice: "9999999999.9999", Net: "-0.0001"},
		{Quantity: "1", UnitListPrice: "-9999999999.9999", Net: "0.0001"},
		{Quantity: "99999999999999999999999999999999999999", UnitListPrice: "99999999999999999999999999999999999999", Net: "0"},
	} {
		got, e := salesbatch.DeriveAmounts(in)
		if e != salesbatch.ErrAmounts || got != (salesbatch.Amounts{}) {
			t.Fatal("rounded/clamped/partial amounts", got, e)
		}
	}
}

func TestDeriveAmountsRejectsMalformedUnknownAndUnboundedOperands(t *testing.T) {
	for _, bad := range []string{"", "NULL", "NaN", "Inf", "1e2", "+1", "01", "-01", ".5", "1.", "1,00", " 1", "1 ", "1\n", "\x00", "１２", "--1", strings.Repeat("9", 39), "0." + strings.Repeat("0", 38) + "1", "1." + strings.Repeat("1", 38), strings.Repeat("1", 100000)} {
		for _, which := range []int{0, 1, 2} {
			in := salesbatch.AmountInputs{Quantity: "1", UnitListPrice: "1", Net: "1"}
			switch which {
			case 0:
				in.Quantity = bad
			case 1:
				in.UnitListPrice = bad
			case 2:
				in.Net = bad
			}
			got, e := salesbatch.DeriveAmounts(in)
			if e != salesbatch.ErrAmounts || got != (salesbatch.Amounts{}) {
				t.Fatal("malformed/unknown source became amount", e)
			}
		}
	}
}
