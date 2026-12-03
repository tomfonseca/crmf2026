package soldcore_test

import (
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

// Synthetic metadata fixture for the selected profile only, no records or full
// ERP schema. It declares the essential types already evidenced privately.
func metadata() soldcore.SourceMetadata {
	return soldcore.SourceMetadata{Database: "gerente", Table: "movment", Columns: []soldcore.SourceColumn{
		{Name: "filial_id", SQLType: "int(11)", Nullable: "NO"},
		{Name: "movment_id", SQLType: "bigint(20)", Nullable: "NO"},
		{Name: "numlanc", SQLType: "bigint(20)", Nullable: "NO"},
		{Name: "data_hora", SQLType: "datetime", Nullable: "NO"},
		{Name: "quanti_uni", SQLType: "int(11)", Nullable: "NO"},
		{Name: "preco_cad", SQLType: "decimal(11,2)", Nullable: "NO"},
		{Name: "valor_tot", SQLType: "decimal(11,2)", Nullable: "YES"},
		{Name: "oper", SQLType: "tinyint(4)", Nullable: "NO"},
		{Name: "E_S", SQLType: "char(1)", Nullable: "NO"},
		{Name: "apagado", SQLType: "char(1)", Nullable: "YES"},
		{Name: "cancelado", SQLType: "char(1)", Nullable: "YES"},
	}, PrimaryKey: []soldcore.SourceIndexColumn{{Index: "PRIMARY", NonUnique: 0, Ordinal: 1, Name: "filial_id"}, {Index: "PRIMARY", NonUnique: 0, Ordinal: 2, Name: "movment_id"}}}
}
func checkedShape(t testing.TB) soldcore.CheckedShape {
	t.Helper()
	shape, e := soldcore.CheckMetadata(metadata())
	if e != nil {
		t.Fatal(e)
	}
	return shape
}
func TestChecksOnlyExactDeclaredProjectionAndCanonicalizesMetadataArrivalOrder(t *testing.T) {
	a, e := soldcore.CheckMetadata(metadata())
	if e != nil || len(a.SHA256()) != 64 {
		t.Fatal("declared source shape", a.SHA256(), e)
	}
	m := metadata()
	for i, j := 0, len(m.Columns)-1; i < j; i, j = i+1, j-1 {
		m.Columns[i], m.Columns[j] = m.Columns[j], m.Columns[i]
	}
	m.PrimaryKey[0], m.PrimaryKey[1] = m.PrimaryKey[1], m.PrimaryKey[0]
	b, e := soldcore.CheckMetadata(m)
	if e != nil || a.SHA256() != b.SHA256() {
		t.Fatal("metadata arrival order changed fingerprint", e)
	}
}
