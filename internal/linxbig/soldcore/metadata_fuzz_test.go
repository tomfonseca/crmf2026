package soldcore_test

import (
	"reflect"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

func FuzzMetadataPermutationAndSingleFieldDrift(f *testing.F) {
	f.Add([]byte{1, 2, 7, 3}, uint8(0), uint8(0), "int(11)")
	f.Add([]byte{}, uint8(1), uint8(1), "bigint(20) unsigned")
	f.Add([]byte{255, 0}, uint8(6), uint8(2), "YES")
	const golden = "dc7a9ded7925dc34f1801c566b11e85940c67d0b769d8695cf6d34ab95ec3b60"
	f.Fuzz(func(t *testing.T, swaps []byte, index, field uint8, replacement string) {
		if len(swaps) > 64 {
			return
		}
		m := metadata()
		for i := 0; i+1 < len(swaps); i += 2 {
			a, b := int(swaps[i])%len(m.Columns), int(swaps[i+1])%len(m.Columns)
			m.Columns[a], m.Columns[b] = m.Columns[b], m.Columns[a]
		}
		before := append([]soldcore.SourceColumn(nil), m.Columns...)
		shape, e := soldcore.CheckMetadata(m)
		if e != nil || shape.SHA256() != golden || !reflect.DeepEqual(before, m.Columns) {
			t.Fatal("permutation changed profile or mutated input", e)
		}
		c := &m.Columns[int(index)%len(m.Columns)]
		var original string
		switch field % 3 {
		case 0:
			original = c.Name
			c.Name = replacement
		case 1:
			original = c.SQLType
			c.SQLType = replacement
		case 2:
			original = c.Nullable
			c.Nullable = replacement
		}
		shape, e = soldcore.CheckMetadata(m)
		if replacement == original {
			if e != nil || shape.SHA256() != golden {
				t.Fatal("unchanged declaration rejected", e)
			}
		} else if e != soldcore.ErrShape || shape != (soldcore.CheckedShape{}) {
			t.Fatal("metadata drift admitted or partial", e)
		}
	})
}
