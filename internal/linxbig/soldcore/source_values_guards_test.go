package soldcore_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/storetime"
	"strings"
	"testing"
)

func TestSourceValuesRejectPresenceNULLWidthAndLexicalLossBeforeNarrowing(t *testing.T) {
	p := projector(t)
	for _, tt := range []struct {
		name  string
		field int
		value *string
	}{
		{"missing filial", 0, nil}, {"missing movement", 1, nil}, {"missing coupon", 2, nil}, {"missing date", 3, nil}, {"missing quantity", 4, nil}, {"missing price", 5, nil}, {"missing operation", 7, nil}, {"missing ES", 8, nil},
		{"filial overflow", 0, text("2147483648")}, {"filial underflow", 0, text("-2147483649")},
		{"movement overflow", 1, text("9223372036854775808")}, {"coupon underflow", 2, text("-9223372036854775809")},
		{"quantity overflow", 4, text("2147483648")}, {"operation truncation", 7, text("258")}, {"operation underflow", 7, text("-129")},
		{"integer fraction", 4, text("2.0")}, {"integer exponent", 1, text("2e1")}, {"integer plus", 1, text("+23")}, {"integer leading zero", 1, text("023")}, {"negative zero key", 1, text("-0")},
		{"integer whitespace", 1, text(" 23")}, {"SQL NULL text", 1, text("NULL")},
		{"price scale", 5, text("5.250")}, {"net NULL text", 6, text("NULL")}, {"price exponent", 5, text("5e1")}, {"source precision", 6, text("1000000000.00")},
		{"bad datetime width", 3, text("2026-04-30T23:59:59Z")}, {"two char flag", 9, text("NN")}, {"invalid UTF8 char", 8, text(string([]byte{0xff}))}, {"oversized integer", 1, text(strings.Repeat("9", 100000))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			names, values := sourceValues()
			values[tt.field] = tt.value
			got, e := p.ProjectValues(names, values)
			if e != soldcore.ErrValues || got != (soldcore.Candidate{}) {
				t.Fatal("source value omitted/coerced/truncated or partial", e)
			}
		})
	}
}
func TestSourceValuesNamesAndCellCountsMustMatchExactly(t *testing.T) {
	p := projector(t)
	for _, tt := range []struct {
		name   string
		change func(*[]string, *[]*string)
	}{
		{"missing names", func(n *[]string, v *[]*string) { *n = (*n)[1:] }},
		{"missing cells", func(n *[]string, v *[]*string) { *v = (*v)[1:] }},
		{"extra names and cells", func(n *[]string, v *[]*string) {
			*n = append(*n, "unexpected_field")
			*v = append(*v, text("synthetic"))
		}},
		{"duplicate name", func(n *[]string, v *[]*string) { (*n)[1] = (*n)[0] }},
		{"unknown name", func(n *[]string, v *[]*string) { (*n)[0] = "unexpected_field" }},
		{"name case", func(n *[]string, v *[]*string) { (*n)[8] = "e_s" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n, v := sourceValues()
			tt.change(&n, &v)
			got, e := p.ProjectValues(n, v)
			if e != soldcore.ErrValues || got != (soldcore.Candidate{}) {
				t.Fatal("malformed source columns mapped", e)
			}
		})
	}
}
func TestSourceValuesPreserveNullableStatesAndDoNotClassifyUnknownAsZeroOrReturn(t *testing.T) {
	p := projector(t)
	for _, tt := range []struct {
		field int
		value *string
		err   error
	}{
		{6, nil, soldcore.ErrSource}, {9, nil, soldcore.ErrOutsideProfile}, {10, nil, soldcore.ErrOutsideProfile},
		{7, text("7"), soldcore.ErrOutsideProfile}, {8, text("E"), soldcore.ErrOutsideProfile},
		{3, text("0000-00-00 00:00:00"), storetime.ErrDate}, {3, text("2018-11-04 00:30:00"), storetime.ErrNonexistent},
	} {
		n, v := sourceValues()
		v[tt.field] = tt.value
		got, e := p.ProjectValues(n, v)
		if e != tt.err || got != (soldcore.Candidate{}) {
			t.Fatal("nullable/source status/time coerced", e)
		}
	}
	n, v := sourceValues()
	v[0] = text("102")
	v[1] = text("invalid")
	v[5] = nil
	v[3] = nil
	got, e := p.ProjectValues(n, v)
	if e != soldcore.ErrStore || got != (soldcore.Candidate{}) {
		t.Fatal("foreign store interpreted before binding check", e)
	}
}
func TestSourceValuesSignedIntegerBoundariesArePreservedExactly(t *testing.T) {
	p := projector(t)
	n, v := sourceValues()
	v[1] = text("-9223372036854775808")
	v[2] = text("9223372036854775807")
	v[4] = text("-2147483648")
	v[5] = text("0.00")
	v[6] = text("0.00")
	got, e := p.ProjectValues(n, v)
	if e != nil || got.SourceRowKey != "linxbig/movment/101/-9223372036854775808" || got.SourceSaleKey != "linxbig/coupon/101/9223372036854775807" || got.Amounts.Quantity != "-2147483648.0000" {
		t.Fatal("integer boundary lost", e)
	}
}
