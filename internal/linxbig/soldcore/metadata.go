package soldcore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"sort"
)

const ShapeVersion = "linxbig-sold-shape/v1"

var ErrShape = errors.New("linx sold core metadata outside pinned source shape")

// SourceMetadata describes ONLY the selected projection, not SELECT * or the
// whole source schema. Trusted adapter must obtain it from the actual source.
// This declaration itself proves no server identity, freshness, role or snapshot.
type SourceMetadata struct {
	Database, Table string
	Columns         []SourceColumn
	PrimaryKey      []SourceIndexColumn
}
type SourceColumn struct{ Name, SQLType, Nullable string }
type SourceIndexColumn struct {
	Index              string
	NonUnique, Ordinal int
	Name               string
}

// CheckedShape is opaque, declaration-only and retains NO caller slices. It is
// not serializable authority, source attestation, receipt or row-range proof.
type CheckedShape struct {
	checked bool
	digest  [32]byte
}

func (s CheckedShape) SHA256() string {
	if !s.checked {
		return ""
	}
	return hex.EncodeToString(s.digest[:])
}

var selectedShape = [...]SourceColumn{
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
}

func shapeField(h hash.Hash, s string) { _, _ = h.Write([]byte(s)); _, _ = h.Write([]byte{0}) }

// CheckMetadata rejects missing/extra/duplicate columns and ANY observed shape
// drift. Exact MariaDB types/display widths/case/nullability are deliberate pins,
// not a general SQL-type equivalence parser. No I/O, clock, normalization/retry.
// Caller keeps metadata immutable during this call. All failures return ZERO.
func CheckMetadata(m SourceMetadata) (CheckedShape, error) {
	if m.Database != "gerente" || m.Table != "movment" || len(m.Columns) != len(selectedShape) || len(m.PrimaryKey) != 2 {
		return CheckedShape{}, ErrShape
	}
	seen := make(map[string]bool, len(selectedShape))
	for _, c := range m.Columns {
		if len(c.Name) > 64 || len(c.SQLType) > 64 || len(c.Nullable) > 3 || seen[c.Name] {
			return CheckedShape{}, ErrShape
		}
		match := false
		for _, want := range selectedShape {
			if c == want {
				match = true
				break
			}
		}
		if !match {
			return CheckedShape{}, ErrShape
		}
		seen[c.Name] = true
	}
	var pk [2]string
	for _, k := range m.PrimaryKey {
		if k.Index != "PRIMARY" || k.NonUnique != 0 || k.Ordinal < 1 || k.Ordinal > 2 || pk[k.Ordinal-1] != "" {
			return CheckedShape{}, ErrShape
		}
		pk[k.Ordinal-1] = k.Name
	}
	if pk[0] != "filial_id" || pk[1] != "movment_id" {
		return CheckedShape{}, ErrShape
	}
	// Canonical byte format is fixed independently of input slice order.
	cols := append([]SourceColumn(nil), m.Columns...)
	sort.Slice(cols, func(i, j int) bool { return cols[i].Name < cols[j].Name })
	h := sha256.New()
	shapeField(h, "CRMF/"+ShapeVersion)
	shapeField(h, m.Database)
	shapeField(h, m.Table)
	for _, c := range cols {
		shapeField(h, c.Name)
		shapeField(h, c.SQLType)
		shapeField(h, c.Nullable)
	}
	shapeField(h, "PRIMARY")
	shapeField(h, pk[0])
	shapeField(h, pk[1])
	var out CheckedShape
	out.checked = true
	copy(out.digest[:], h.Sum(nil))
	return out, nil
}
