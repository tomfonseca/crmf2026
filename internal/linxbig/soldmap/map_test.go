package soldmap_test

import (
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/salesbatch"
	"testing"
)

func ptr(s string) *string { return &s }
func metadata() soldcore.SourceMetadata {
	return soldcore.SourceMetadata{Database: "gerente", Table: "movment", Columns: []soldcore.SourceColumn{
		{Name: "filial_id", SQLType: "int(11)", Nullable: "NO"}, {Name: "movment_id", SQLType: "bigint(20)", Nullable: "NO"}, {Name: "numlanc", SQLType: "bigint(20)", Nullable: "NO"}, {Name: "data_hora", SQLType: "datetime", Nullable: "NO"}, {Name: "quanti_uni", SQLType: "int(11)", Nullable: "NO"}, {Name: "preco_cad", SQLType: "decimal(11,2)", Nullable: "NO"}, {Name: "valor_tot", SQLType: "decimal(11,2)", Nullable: "YES"}, {Name: "oper", SQLType: "tinyint(4)", Nullable: "NO"}, {Name: "E_S", SQLType: "char(1)", Nullable: "NO"}, {Name: "apagado", SQLType: "char(1)", Nullable: "YES"}, {Name: "cancelado", SQLType: "char(1)", Nullable: "YES"}, {Name: "produto_id", SQLType: "int(11)", Nullable: "NO"},
	}, PrimaryKey: []soldcore.SourceIndexColumn{{Index: "PRIMARY", NonUnique: 0, Ordinal: 1, Name: "filial_id"}, {Index: "PRIMARY", NonUnique: 0, Ordinal: 2, Name: "movment_id"}}}
}
func source() ([]string, []*string) {
	return []string{"filial_id", "movment_id", "numlanc", "data_hora", "quanti_uni", "preco_cad", "valor_tot", "oper", "E_S", "apagado", "cancelado", "produto_id"}, []*string{ptr("101"), ptr("23"), ptr("17"), ptr("2026-04-30 23:59:59"), ptr("2"), ptr("5.25"), ptr("9.50"), ptr("2"), ptr("S"), ptr("N"), ptr("N"), ptr("31")}
}
func mapper(t testing.TB) *soldmap.Mapper {
	t.Helper()
	p, e := soldmap.New(101, "America/Sao_Paulo", metadata())
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestMapsSourceProductAndConfirmedSoldCoreIntoActualCanonicalItem(t *testing.T) {
	p := mapper(t)
	names, values := source()
	got, e := p.MapValues(names, values)
	want := salesbatch.Item{RowKey: "linxbig/movment/101/23", SaleKey: "linxbig/coupon/101/17", ProductID: "linxbig/product/101/31", Day: "2026-04-30", SoldAt: "2026-05-01T02:59:59Z", Quantity: "2.0000", Gross: "10.5000", Discount: "1.0000", Net: "9.5000", Status: "sold"}
	if e != nil || got.Item != want || got.Version != soldmap.Version || len(got.SourceShapeSHA256) != 64 || len(got.TimeRulesSHA256) != 64 {
		t.Fatal("source/canonical mapping or provenance", got, e)
	}
	summary, e := salesbatch.Summarize([]salesbatch.Item{got.Item})
	if e != nil || len(summary.Stores) != 1 || summary.Stores[0].Net != "9.5000" || summary.Stores[0].Coupons != 1 || summary.Stores[0].Cost != nil || summary.Stores[0].CostStatus != "unvalidated" || summary.Sellers[0].Seller != nil || summary.Groups[0].Group != nil {
		t.Fatal("actual canonical summary lost source/unknown semantics", summary, e)
	}
}
