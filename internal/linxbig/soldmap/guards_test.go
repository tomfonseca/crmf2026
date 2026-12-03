package soldmap_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/storetime"
	"testing"
)

func TestRejectsMetadataDriftWithoutBroadeningCoreOrRetainingCallerSlices(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*soldcore.SourceMetadata)
	}{
		{"missing product", func(m *soldcore.SourceMetadata) { m.Columns = m.Columns[:11] }},
		{"extra", func(m *soldcore.SourceMetadata) {
			m.Columns = append(m.Columns, soldcore.SourceColumn{Name: "unexpected_field"})
		}},
		{"duplicate product", func(m *soldcore.SourceMetadata) { m.Columns[0] = m.Columns[11] }},
		{"unsigned product", func(m *soldcore.SourceMetadata) { m.Columns[11].SQLType = "int(11) unsigned" }},
		{"product wider", func(m *soldcore.SourceMetadata) { m.Columns[11].SQLType = "bigint(20)" }},
		{"nullable product", func(m *soldcore.SourceMetadata) { m.Columns[11].Nullable = "YES" }},
		{"core changed", func(m *soldcore.SourceMetadata) { m.Columns[5].SQLType = "decimal(12,2)" }},
		{"PK changed", func(m *soldcore.SourceMetadata) { m.PrimaryKey[0].Ordinal = 2 }},
		{"wrong source", func(m *soldcore.SourceMetadata) { m.Database = "other" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := metadata()
			tt.change(&m)
			p, e := soldmap.New(101, "America/Sao_Paulo", m)
			if p != nil || e != soldmap.ErrMetadata {
				t.Fatal("metadata drift accepted", e)
			}
		})
	}
	m := metadata()
	p, e := soldmap.New(101, "America/Sao_Paulo", m)
	if e != nil {
		t.Fatal(e)
	}
	m.Columns[11].Nullable = "YES"
	m.PrimaryKey[0].Name = "other"
	n, v := source()
	got, e := p.MapValues(n, v)
	if e != nil || got.Item.ProductID != "linxbig/product/101/31" {
		t.Fatal("mapper retained caller metadata", e)
	}
	for _, p := range []*soldmap.Mapper{nil, new(soldmap.Mapper)} {
		got, e := p.MapValues(n, v)
		if e != soldcore.ErrConfiguration || got != (soldmap.Mapped{}) {
			t.Fatal("zero mapper", e)
		}
	}
}
func TestProductReferenceIsExactSignedSourceIDNotFabricatedCatalogIdentity(t *testing.T) {
	p := mapper(t)
	for _, bad := range []*string{nil, ptr(""), ptr("2147483648"), ptr("-2147483649"), ptr("31.0"), ptr("+31"), ptr("031"), ptr("-0"), ptr("NULL"), ptr("1e1")} {
		n, v := source()
		v[11] = bad
		got, e := p.MapValues(n, v)
		if e != soldmap.ErrProduct || got != (soldmap.Mapped{}) {
			t.Fatal("product reference truncated/defaulted/partial", e)
		}
	}
	n, v := source()
	v[11] = ptr("0")
	got, e := p.MapValues(n, v)
	if e != nil || got.Item.ProductID != "linxbig/product/101/0" {
		t.Fatal("explicit zero source reference rewritten as missing", e)
	}
	v[11] = ptr("-2147483648")
	got, e = p.MapValues(n, v)
	if e != nil || got.Item.ProductID != "linxbig/product/101/-2147483648" {
		t.Fatal("negative source product rewritten", e)
	}
	// No directory lookup occurred: key is a source reference, not proof the
	// referenced catalog exists or permission to insert a fabricated dimension.
}
func TestColumnsScopeStatesAndTimeErrorsRemainZeroAndNoImplicitReturn(t *testing.T) {
	p := mapper(t)
	for _, tt := range []struct {
		name   string
		change func(*[]string, *[]*string)
		err    error
	}{
		{"missing product", func(n *[]string, v *[]*string) { *n = (*n)[:11]; *v = (*v)[:11] }, soldcore.ErrValues},
		{"extra", func(n *[]string, v *[]*string) {
			*n = append(*n, "unexpected_field")
			*v = append(*v, ptr("synthetic"))
		}, soldcore.ErrValues},
		{"duplicate product", func(n *[]string, v *[]*string) { (*n)[0] = "produto_id" }, soldcore.ErrValues},
		{"unknown name", func(n *[]string, v *[]*string) { (*n)[11] = "other" }, soldcore.ErrValues},
		{"foreign binding before product", func(n *[]string, v *[]*string) { (*v)[0] = ptr("102"); (*v)[11] = nil }, soldcore.ErrStore},
		{"cancelled", func(n *[]string, v *[]*string) { (*v)[10] = ptr("S") }, soldcore.ErrOutsideProfile},
		{"unclassified", func(n *[]string, v *[]*string) { (*v)[7] = ptr("7") }, soldcore.ErrOutsideProfile},
		{"NULL net", func(n *[]string, v *[]*string) { (*v)[6] = nil }, soldcore.ErrSource},
		{"fold", func(n *[]string, v *[]*string) { (*v)[3] = ptr("2018-02-17 23:30:00") }, storetime.ErrAmbiguous},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n, v := source()
			tt.change(&n, &v)
			got, e := p.MapValues(n, v)
			if e != tt.err || got != (soldmap.Mapped{}) {
				t.Fatal("invalid mapping admitted/partial/invented status", e)
			}
		})
	}
}
func TestActualCanonicalSummarySharedCouponNegativesAndDateCorrections(t *testing.T) {
	p := mapper(t)
	n, v := source()
	a, e := p.MapValues(n, v)
	if e != nil {
		t.Fatal(e)
	}
	// Full pair permutation preserves pairing, metadata shape and output.
	n[0], n[11] = n[11], n[0]
	v[0], v[11] = v[11], v[0]
	reordered, e := p.MapValues(n, v)
	if e != nil || reordered != a {
		t.Fatal("column order guessed", e)
	}
	n, v = source()
	v[1] = ptr("24")
	v[6] = ptr("-0.09")
	b, e := p.MapValues(n, v)
	if e != nil || b.Item.Status != "sold" {
		t.Fatal("negative sold row reclassified", e)
	}
	summary, e := salesbatch.Summarize([]salesbatch.Item{a.Item, b.Item})
	if e != nil || summary.Stores[0].Coupons != 1 || summary.Stores[0].Net != "9.4100" || summary.Sellers[0].Seller != nil {
		t.Fatal("canonical integration", summary, e)
	}
	duplicate, e := salesbatch.Summarize([]salesbatch.Item{a.Item, a.Item})
	if e != salesbatch.ErrInvalid || duplicate.InputRows != 0 || duplicate.Stores != nil {
		t.Fatal("duplicate canonical source key admitted/partial", e)
	}
	n, v = source()
	v[3] = ptr("2026-03-01 10:00:00")
	v[11] = ptr("32")
	c, e := p.MapValues(n, v)
	if e != nil || c.Item.RowKey != a.Item.RowKey || c.Item.SaleKey != a.Item.SaleKey || c.Item.Day == a.Item.Day || c.Item.ProductID == a.Item.ProductID {
		t.Fatal("date/product correction rewrote original PK", e)
	}
	// New expected source store means another product/coupon namespace, not adoption.
	other, e := soldmap.New(102, "America/Sao_Paulo", metadata())
	if e != nil {
		t.Fatal(e)
	}
	v[0] = ptr("102")
	d, e := other.MapValues(n, v)
	if e != nil || c.Item.ProductID == d.Item.ProductID || c.Item.SaleKey == d.Item.SaleKey {
		t.Fatal("source stores merged", e)
	}
}
