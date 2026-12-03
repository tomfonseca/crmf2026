package soldcore_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

func FuzzTypedSoldCorePreservesScopeKeysAndIntegerSourceArithmetic(f *testing.F) {
	p, e := soldcore.New(101, "America/Sao_Paulo", checkedShape(f))
	if e != nil {
		f.Fatal(e)
	}
	f.Add(int32(2), int64(23), int64(17), int8(2), false)
	f.Add(int32(-2147483648), int64(-9223372036854775808), int64(9223372036854775807), int8(3), false)
	f.Add(int32(0), int64(0), int64(0), int8(7), false)
	f.Add(int32(1), int64(-1), int64(1), int8(2), true)
	f.Fuzz(func(t *testing.T, q int32, id, coupon int64, op int8, foreign bool) {
		r := raw()
		r.QuantiUni = q
		r.MovmentID = id
		r.NumLanc = coupon
		r.Oper = op
		r.PrecoCad = "1.25"
		r.ValorTot = text("0.00")
		if foreign {
			r.FilialID = 102
		}
		got, e := p.Project(r)
		var wantErr error
		if foreign {
			wantErr = soldcore.ErrStore
		} else if op != 2 && op != 3 {
			wantErr = soldcore.ErrOutsideProfile
		}
		if wantErr != nil {
			if e != wantErr || got != (soldcore.Candidate{}) {
				t.Fatal("scope/state mismatch admitted or partial", e)
			}
			return
		}
		if e != nil {
			t.Fatal(e)
		}
		// Independent integer cents oracle: source int32 quantity *125 fits int64.
		cents := int64(q) * 125
		sign := ""
		if cents < 0 {
			sign = "-"
			cents = -cents
		}
		gross := fmt.Sprintf("%s%d.%02d00", sign, cents/100, cents%100)
		if got.Amounts.Gross != gross || got.Amounts.Discount != gross || got.Amounts.Net != "0.0000" {
			t.Fatal("source integer arithmetic lost")
		}
		parts := strings.Split(got.SourceRowKey, "/")
		sale := strings.Split(got.SourceSaleKey, "/")
		if len(parts) != 4 || len(sale) != 4 || parts[2] != "101" || sale[2] != "101" {
			t.Fatal("scope escaped")
		}
		key, err := strconv.ParseInt(parts[3], 10, 64)
		saleID, saleErr := strconv.ParseInt(sale[3], 10, 64)
		if err != nil || saleErr != nil || key != id || saleID != coupon {
			t.Fatal("signed stable identity changed")
		}
	})
}
