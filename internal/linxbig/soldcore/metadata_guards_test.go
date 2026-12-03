package soldcore_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

func TestMetadataGoldenAndNoRetainedOrMutatedCallerSlices(t *testing.T) {
	const golden = "dc7a9ded7925dc34f1801c566b11e85940c67d0b769d8695cf6d34ab95ec3b60" // independent Python hashlib,315canonical bytes.
	m := metadata()
	cols := append([]soldcore.SourceColumn(nil), m.Columns...)
	pk := append([]soldcore.SourceIndexColumn(nil), m.PrimaryKey...)
	shape, e := soldcore.CheckMetadata(m)
	if e != nil || shape.SHA256() != golden {
		t.Fatal("independent canonical metadata golden", shape.SHA256(), e)
	}
	if !reflect.DeepEqual(m.Columns, cols) || !reflect.DeepEqual(m.PrimaryKey, pk) {
		t.Fatal("checker mutated caller metadata")
	}
	m.Columns[0].SQLType = "bigint(20)"
	m.PrimaryKey[0].Name = "unexpected"
	if shape.SHA256() != golden {
		t.Fatal("accepted declaration retained caller slices")
	}
	bad, e := soldcore.CheckMetadata(m)
	if e != soldcore.ErrShape || bad != (soldcore.CheckedShape{}) || bad.SHA256() != "" {
		t.Fatal("changed declaration recheck accepted/partial", e)
	}
	// Old shape remains a snapshot of a declaration, NOT a watch/TTL/current-schema
	// proof. Future source adapter must recapture and verify actual metadata.
}

func TestMetadataRejectsColumnDriftMissingExtrasDuplicatesAndUnknownNullability(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*soldcore.SourceMetadata)
	}{
		{"database", func(m *soldcore.SourceMetadata) { m.Database = "different" }},
		{"table", func(m *soldcore.SourceMetadata) { m.Table = "other" }},
		{"empty columns", func(m *soldcore.SourceMetadata) { m.Columns = nil }},
		{"missing", func(m *soldcore.SourceMetadata) { m.Columns = m.Columns[1:] }},
		{"extra", func(m *soldcore.SourceMetadata) {
			m.Columns = append(m.Columns, soldcore.SourceColumn{Name: "unexpected_field", SQLType: "text", Nullable: "YES"})
		}},
		{"duplicate", func(m *soldcore.SourceMetadata) { m.Columns[1] = m.Columns[0] }},
		{"unknown same count", func(m *soldcore.SourceMetadata) { m.Columns[0].Name = "unexpected_field" }},
		{"column case", func(m *soldcore.SourceMetadata) { m.Columns[8].Name = "e_s" }},
		{"signedness", func(m *soldcore.SourceMetadata) { m.Columns[0].SQLType = "int(11) unsigned" }},
		{"integer narrowing", func(m *soldcore.SourceMetadata) { m.Columns[1].SQLType = "int(11)" }},
		{"quantity decimal", func(m *soldcore.SourceMetadata) { m.Columns[4].SQLType = "decimal(11,2)" }},
		{"decimal precision", func(m *soldcore.SourceMetadata) { m.Columns[5].SQLType = "decimal(12,2)" }},
		{"decimal scale", func(m *soldcore.SourceMetadata) { m.Columns[6].SQLType = "decimal(11,3)" }},
		{"nullable net removed", func(m *soldcore.SourceMetadata) { m.Columns[6].Nullable = "NO" }},
		{"nullable quantity", func(m *soldcore.SourceMetadata) { m.Columns[4].Nullable = "YES" }},
		{"missing nullable marker", func(m *soldcore.SourceMetadata) { m.Columns[0].Nullable = "" }},
		{"datetime precision", func(m *soldcore.SourceMetadata) { m.Columns[3].SQLType = "datetime(6)" }},
		{"char widened", func(m *soldcore.SourceMetadata) { m.Columns[8].SQLType = "varchar(1)" }},
		{"oversize type", func(m *soldcore.SourceMetadata) { m.Columns[0].SQLType = strings.Repeat("x", 10000) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := metadata()
			tt.change(&m)
			shape, e := soldcore.CheckMetadata(m)
			if e != soldcore.ErrShape || shape != (soldcore.CheckedShape{}) {
				t.Fatal("metadata drift/extra accepted or partial", e)
			}
		})
	}
}

func TestMetadataRejectsMissingReorderedDuplicateOrNonUniquePrimaryKey(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*soldcore.SourceMetadata)
	}{
		{"missing", func(m *soldcore.SourceMetadata) { m.PrimaryKey = nil }},
		{"extra", func(m *soldcore.SourceMetadata) { m.PrimaryKey = append(m.PrimaryKey, m.PrimaryKey[0]) }},
		{"order changed", func(m *soldcore.SourceMetadata) {
			m.PrimaryKey[0].Name, m.PrimaryKey[1].Name = m.PrimaryKey[1].Name, m.PrimaryKey[0].Name
		}},
		{"ordinal duplicate", func(m *soldcore.SourceMetadata) { m.PrimaryKey[1].Ordinal = 1 }},
		{"ordinal zero", func(m *soldcore.SourceMetadata) { m.PrimaryKey[0].Ordinal = 0 }},
		{"ordinal negative", func(m *soldcore.SourceMetadata) { m.PrimaryKey[0].Ordinal = -1 }},
		{"ordinal too large", func(m *soldcore.SourceMetadata) { m.PrimaryKey[0].Ordinal = 1000000 }},
		{"not primary", func(m *soldcore.SourceMetadata) { m.PrimaryKey[0].Index = "other_index" }},
		{"not unique", func(m *soldcore.SourceMetadata) { m.PrimaryKey[1].NonUnique = 1 }},
		{"wrong nonunique marker", func(m *soldcore.SourceMetadata) { m.PrimaryKey[1].NonUnique = -1 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := metadata()
			tt.change(&m)
			shape, e := soldcore.CheckMetadata(m)
			if e != soldcore.ErrShape || shape != (soldcore.CheckedShape{}) {
				t.Fatal("primary key drift accepted/partial", e)
			}
		})
	}
}
