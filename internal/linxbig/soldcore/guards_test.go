package soldcore_test

import (
	"math"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/storetime"
)

func projector(t *testing.T) *soldcore.Projector {
	t.Helper()
	p, e := soldcore.New(101, "America/Sao_Paulo", checkedShape(t))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestOutsideStatesAndNULLFlagsNeverBecomeEmptySuccessOrInventedReturn(t *testing.T) {
	p := projector(t)
	for _, change := range []func(*soldcore.Row){
		func(r *soldcore.Row) { r.Oper = 7 }, func(r *soldcore.Row) { r.Oper = 0 }, func(r *soldcore.Row) { r.Oper = -128 },
		func(r *soldcore.Row) { r.ES = "E" }, func(r *soldcore.Row) { r.ES = "s" }, func(r *soldcore.Row) { r.ES = "" },
		func(r *soldcore.Row) { r.Apagado = nil }, func(r *soldcore.Row) { r.Apagado = text("S") }, func(r *soldcore.Row) { r.Apagado = text("n") },
		func(r *soldcore.Row) { r.Cancelado = nil }, func(r *soldcore.Row) { r.Cancelado = text("S") }, func(r *soldcore.Row) { r.Cancelado = text("N ") },
	} {
		r := raw()
		change(&r)
		got, e := p.Project(r)
		if e != soldcore.ErrOutsideProfile || got != (soldcore.Candidate{}) {
			t.Fatal("outside predicate accepted/partial", got, e)
		}
	}
}
func TestNullableNetAndSourceDecimalPrecisionAreNotCoerced(t *testing.T) {
	p := projector(t)
	for _, bad := range []string{"", "0", "1.0", "1.000", "+1.00", "01.00", "1e2", "NaN", "1000000000.00", "1,00", " 1.00", "1.00\n"} {
		for _, field := range []string{"price", "net"} {
			r := raw()
			if field == "price" {
				r.PrecoCad = bad
			} else {
				r.ValorTot = text(bad)
			}
			got, e := p.Project(r)
			if e != soldcore.ErrSource || got != (soldcore.Candidate{}) {
				t.Fatal("source precision/format guessed", got, e)
			}
		}
	}
	r := raw()
	r.ValorTot = nil
	got, e := p.Project(r)
	if e != soldcore.ErrSource || got != (soldcore.Candidate{}) {
		t.Fatal("NULL net became known zero", e)
	}
}
func TestBindingIsFixedNoRowDrivenAdoptionOrTimezoneDefault(t *testing.T) {
	p := projector(t)
	r := raw()
	r.FilialID = 102
	r.DataHora = "invalid"
	r.ValorTot = nil
	got, e := p.Project(r)
	if e != soldcore.ErrStore || got != (soldcore.Candidate{}) {
		t.Fatal("foreign store adopted or partial", got, e)
	}
	// A mismatch did not mutate the original scope.
	if _, e = p.Project(raw()); e != nil {
		t.Fatal(e)
	}
	for _, zone := range []string{"", "Local", "UTC", "Brazil/East"} {
		p, e := soldcore.New(101, zone, checkedShape(t))
		if p != nil || e != soldcore.ErrConfiguration {
			t.Fatal("implicit timezone", e)
		}
	}
	for _, p := range []*soldcore.Projector{nil, new(soldcore.Projector)} {
		got, e := p.Project(raw())
		if e != soldcore.ErrConfiguration || got != (soldcore.Candidate{}) {
			t.Fatal("zero projector accepted row", e)
		}
	}
}
func TestTimeAndDestinationFailuresPropagateWithoutPartialProjection(t *testing.T) {
	p := projector(t)
	for _, tt := range []struct {
		value string
		err   error
	}{{"0000-00-00 00:00:00", storetime.ErrDate}, {"2018-11-04 00:30:00", storetime.ErrNonexistent}, {"2018-02-17 23:30:00", storetime.ErrAmbiguous}} {
		r := raw()
		r.DataHora = tt.value
		got, e := p.Project(r)
		if e != tt.err || got != (soldcore.Candidate{}) {
			t.Fatal("time failure normalized or partial", got, e)
		}
	}
	r := raw()
	r.QuantiUni = math.MaxInt32
	r.PrecoCad = "999999999.99"
	got, e := p.Project(r)
	if e != salesbatch.ErrAmounts || got != (soldcore.Candidate{}) {
		t.Fatal("wide source product clamped/partial", got, e)
	}
}

func TestSignedKeysAndOriginalIdentitySurviveDateAndValueCorrections(t *testing.T) {
	p := projector(t)
	r := raw()
	r.MovmentID = math.MinInt64
	r.NumLanc = math.MaxInt64
	a, e := p.Project(r)
	if e != nil {
		t.Fatal(e)
	}
	if a.SourceRowKey != "linxbig/movment/101/-9223372036854775808" || a.SourceSaleKey != "linxbig/coupon/101/9223372036854775807" {
		t.Fatal("signed key truncated/hashed/normalized")
	}
	r.DataHora = "2026-03-01 12:00:00"
	r.ValorTot = text("8.00")
	b, e := p.Project(r)
	if e != nil || a.SourceRowKey != b.SourceRowKey || a.SourceSaleKey != b.SourceSaleKey || a.When.BusinessDate == b.When.BusinessDate || a.Amounts.Net == b.Amounts.Net {
		t.Fatal("date/value change replaced stable identity", e)
	}
	r.MovmentID = 0
	r.NumLanc = 0
	b, e = p.Project(r)
	if e != nil || b.SourceRowKey != "linxbig/movment/101/0" {
		t.Fatal("zero PK silently rewritten", e)
	}
	r.FilialID = 102
	other, e := soldcore.New(102, "America/Sao_Paulo", checkedShape(t))
	if e != nil {
		t.Fatal(e)
	}
	c, e := other.Project(r)
	if e != nil || c.SourceSaleKey == b.SourceSaleKey || c.SourceRowKey == b.SourceRowKey {
		t.Fatal("coupon/item crossed source stores", e)
	}
}
func TestZeroAndNegativeOperandsAreNotClassifiedFromSign(t *testing.T) {
	p := projector(t)
	r := raw()
	r.Oper = 3
	r.QuantiUni = -2
	r.PrecoCad = "1.25"
	r.ValorTot = text("-2.00")
	got, e := p.Project(r)
	if e != nil || got.Amounts.Gross != "-2.5000" || got.Amounts.Discount != "-0.5000" || got.Amounts.Net != "-2.0000" {
		t.Fatal("negative arithmetic filtered/reclassified", got, e)
	}
	r.QuantiUni = 0
	r.PrecoCad = "0.00"
	r.ValorTot = text("0.00")
	got, e = p.Project(r)
	if e != nil || got.Amounts.Quantity != "0.0000" || got.Amounts.Net != "0.0000" {
		t.Fatal("explicit zeros lost", got, e)
	}
	r.QuantiUni = math.MinInt32
	r.PrecoCad = "0.00"
	got, e = p.Project(r)
	if e != nil || got.Amounts.Quantity != "-2147483648.0000" {
		t.Fatal("signed INT source bound changed", got, e)
	}
}
