package soldcore_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"math/big"
	"testing"
)

func FuzzSourceIntegerTextIsNeverTruncatedOrDefaulted(f *testing.F) {
	f.Add(uint8(0), "9223372036854775807")
	f.Add(uint8(1), "-9223372036854775809")
	f.Add(uint8(2), "2147483648")
	f.Add(uint8(3), "258")
	f.Add(uint8(4), "101")
	f.Add(uint8(0), "-0")
	p, e := soldcore.New(101, "America/Sao_Paulo", checkedShape(f))
	if e != nil {
		f.Fatal(e)
	}
	f.Fuzz(func(t *testing.T, which uint8, s string) {
		fields := []int{1, 2, 4, 7, 0}
		bits := []uint{64, 64, 32, 8, 32}
		field := int(which) % len(fields)
		n, v := sourceValues()
		v[5] = text("0.00")
		v[6] = text("0.00")
		v[fields[field]] = text(s)
		// Independent ASCII grammar + arbitrary-width magnitude oracle, not ParseInt.
		valid := len(s) > 0 && len(s) <= 20
		digits := s
		if len(digits) > 0 && digits[0] == '-' {
			digits = digits[1:]
			if digits == "0" {
				valid = false
			}
		}
		if len(digits) == 0 || (len(digits) > 1 && digits[0] == '0') {
			valid = false
		}
		for _, c := range []byte(digits) {
			if c < '0' || c > '9' {
				valid = false
			}
		}
		number := new(big.Int)
		if valid {
			var ok bool
			number, ok = number.SetString(s, 10)
			if !ok {
				valid = false
			}
		}
		if valid {
			bound := new(big.Int).Lsh(big.NewInt(1), bits[field]-1)
			max := new(big.Int).Sub(new(big.Int).Set(bound), big.NewInt(1))
			min := new(big.Int).Neg(bound)
			valid = number.Cmp(min) >= 0 && number.Cmp(max) <= 0
		}
		var want error
		if !valid {
			want = soldcore.ErrValues
		} else if fields[field] == 0 && number.Int64() != 101 {
			want = soldcore.ErrStore
		} else if fields[field] == 7 && number.Int64() != 2 && number.Int64() != 3 {
			want = soldcore.ErrOutsideProfile
		}
		got, e := p.ProjectValues(n, v)
		if want != nil {
			if e != want || got != (soldcore.Candidate{}) {
				t.Fatal("invalid source integer admitted/truncated/defaulted or partial", e)
			}
			return
		}
		if e != nil {
			t.Fatal("valid source integer rejected", e)
		}
		if fields[field] == 1 && got.SourceRowKey != "linxbig/movment/101/"+s {
			t.Fatal("movement identity normalized")
		}
	})
}
