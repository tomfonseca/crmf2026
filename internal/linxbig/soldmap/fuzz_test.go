package soldmap_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"math/big"
	"testing"
)

func TestDeclarationFingerprintIsIndependentGoldenAndOrderInvariant(t *testing.T) {
	p := mapper(t)
	n, v := source()
	a, e := p.MapValues(n, v)
	if e != nil || a.SourceShapeSHA256 != "1d8041624061a515f31c63961c93c3179ec1a8657aa06b02f07a1959a47b077b" {
		t.Fatal("profile fingerprint", a, e)
	}
	m := metadata()
	for i, j := 0, len(m.Columns)-1; i < j; i, j = i+1, j-1 {
		m.Columns[i], m.Columns[j] = m.Columns[j], m.Columns[i]
	}
	m.PrimaryKey[0], m.PrimaryKey[1] = m.PrimaryKey[1], m.PrimaryKey[0]
	p, e = soldmap.New(101, "America/Sao_Paulo", m)
	if e != nil {
		t.Fatal(e)
	}
	b, e := p.MapValues(n, v)
	if e != nil || a != b {
		t.Fatal("metadata input order changed declaration fingerprint", e)
	}
}
func FuzzProductCanonicalIntegerAndMapping(f *testing.F) {
	for _, s := range []string{"31", "0", "-0", "+1", "0001", "-2147483648", "2147483647", "2147483648", "-2147483649", "1.0", "NULL", ""} {
		f.Add(s)
	}
	p := mapper(f)
	f.Fuzz(func(t *testing.T, s string) {
		n, v := source()
		v[11] = ptr(s)
		got, e := p.MapValues(n, v)
		// Independent ASCII grammar + big.Int range oracle, not ParseInt/reformat.
		digits := s
		if len(digits) > 0 && digits[0] == '-' {
			digits = digits[1:]
		}
		valid := len(s) > 0 && len(s) <= 11 && len(digits) > 0 && (len(digits) <= 1 || digits[0] != '0') && s != "-0"
		for _, c := range []byte(digits) {
			if c < '0' || c > '9' {
				valid = false
			}
		}
		var x *big.Int
		if valid {
			var ok bool
			x, ok = new(big.Int).SetString(s, 10)
			if !ok {
				valid = false
			}
		}
		if valid && (x.Cmp(big.NewInt(-2147483648)) < 0 || x.Cmp(big.NewInt(2147483647)) > 0) {
			valid = false
		}
		if !valid {
			if e != soldmap.ErrProduct || got != (soldmap.Mapped{}) {
				t.Fatal("noncanonical or overflow product admitted/partial", e)
			}
			return
		}
		if e != nil || got.Item.ProductID != "linxbig/product/101/"+s || got.Item.Seller != nil || got.Item.Group != nil || got.Item.Status != "sold" {
			t.Fatal("exact source reference/unknowns lost", e)
		}
	})
}
