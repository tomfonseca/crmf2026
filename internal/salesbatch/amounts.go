package salesbatch

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
)

var ErrAmounts = errors.New("canonical sale amounts invalid or not exactly representable")

// AmountInputs are explicit mathematical operands, NOT a raw ERP/wire schema.
// A mapper must select/validate authorized source columns and preserve originals.
// Missing/SQL NULL is not a zero string. No cost/status/identity inference occurs.
type AmountInputs struct{ Quantity, UnitListPrice, Net string }

type Amounts struct{ Quantity, Gross, Discount, Net string }

var sourceAmountPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,37})(\.[0-9]{1,38})?$`)

func sourceAmount(raw string) (*big.Rat, bool) {
	if len(raw) > 79 || !sourceAmountPattern.MatchString(raw) {
		return nil, false
	}
	unsigned := strings.TrimPrefix(raw, "-")
	whole, fraction, _ := strings.Cut(unsigned, ".")
	// Bound the UNscaled integer to38 significant digits, including trailing
	// fractional zeros, but not the required zero before a purely fractional value.
	if len(strings.TrimLeft(whole+fraction, "0")) > 38 {
		return nil, false
	}
	n, ok := new(big.Rat).SetString(raw)
	return n, ok
}

func exactCanonicalAmount(n *big.Rat) (string, bool) {
	scaled := new(big.Rat).Mul(n, big.NewRat(10000, 1))
	if !scaled.IsInt() || !scaled.Num().IsInt64() {
		return "", false
	}
	text, e := format(scaled.Num().Int64())
	return text, e == nil
}

// DeriveAmounts computes Gross=UnitListPrice*Quantity and Discount=Gross-Net.
// Every OUTPUT is exactly numeric(14,4); unit price is not a stored output and
// may have extra source precision if the product is exactly representable.
// No float, rounding/truncation/clamping, I/O, clock, retries or retained input.
// Error returns ZERO amounts; callers retain source evidence for diagnosis.
func DeriveAmounts(in AmountInputs) (Amounts, error) {
	q, ok := sourceAmount(in.Quantity)
	if !ok {
		return Amounts{}, ErrAmounts
	}
	price, ok := sourceAmount(in.UnitListPrice)
	if !ok {
		return Amounts{}, ErrAmounts
	}
	net, ok := sourceAmount(in.Net)
	if !ok {
		return Amounts{}, ErrAmounts
	}
	gross := new(big.Rat).Mul(price, q)
	discount := new(big.Rat).Sub(gross, net)
	var texts [4]string
	for i, n := range []*big.Rat{q, gross, discount, net} {
		var valid bool
		texts[i], valid = exactCanonicalAmount(n)
		if !valid {
			return Amounts{}, ErrAmounts
		}
	}
	return Amounts{Quantity: texts[0], Gross: texts[1], Discount: texts[2], Net: texts[3]}, nil
}
