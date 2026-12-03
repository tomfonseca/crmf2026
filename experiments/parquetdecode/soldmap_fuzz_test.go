package parquetdecode_test

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"os"
	"testing"

	"github.com/crmf/crmf/experiments/parquetdecode"
)

func FuzzPhysicalLinxAmountsAgainstIndependentIntegerOracle(f *testing.F) {
	if os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") != "1" {
		f.Skip("isolated physical decode only")
	}
	for _, v := range []struct {
		n int64
		q int32
	}{{0, 0}, {525, 2}, {-9, 1}, {99999999999, 1}, {-99999999999, -1}, {100000000000, 1}, {1, 2147483647}, {99999999999, 2147483647}} {
		f.Add(v.n, v.q)
	}
	f.Fuzz(func(t *testing.T, n int64, qty int32) {
		r := labSales()[:1]
		r[0].qty = qty
		r[0].price = n
		r[0].net = integer(n)
		b := soldFile(t, r)
		got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
		if n <= -100000000000 || n >= 100000000000 {
			if e != parquetdecode.ErrInvalid || len(got.Items) != 0 {
				t.Fatal("physical precision bound lost", e)
			}
			return
		}
		gross := new(big.Int).Mul(big.NewInt(n), big.NewInt(int64(qty)))
		discount := new(big.Int).Sub(new(big.Int).Set(gross), big.NewInt(n))
		limit := big.NewInt(99999999999999)
		for _, v := range []*big.Int{gross, discount, big.NewInt(n)} {
			coefficient := new(big.Int).Mul(v, big.NewInt(100))
			coefficient.Abs(coefficient)
			if coefficient.Cmp(limit) > 0 {
				if !errors.Is(e, parquetdecode.ErrMapping) || got.Items != nil {
					t.Fatal("unrepresentable destination admitted", e)
				}
				return
			}
		}
		literal := func(n *big.Int) string { return new(big.Rat).SetFrac(n, big.NewInt(100)).FloatString(4) }
		if e != nil || len(got.Items) != 1 || got.Items[0].Gross != literal(gross) || got.Items[0].Discount != literal(discount) || got.Items[0].Net != literal(big.NewInt(n)) || got.Items[0].Status != "sold" || got.Items[0].Seller != nil || got.Items[0].Group != nil {
			t.Fatal("physical exact values differ from independent integer oracle", e)
		}
	})
}
