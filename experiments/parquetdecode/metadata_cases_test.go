package parquetdecode_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/apache/arrow-go/v18/parquet/metadata"
	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/testparquet"
)

func TestDoesNotTrustDeclaredRowsOrExternalColumns(t *testing.T) {
	fixture(t)
	cases := map[string]func(*metadata.FileMetaData){
		"file count":      func(m *metadata.FileMetaData) { m.NumRows = 123 },
		"negative count":  func(m *metadata.FileMetaData) { m.NumRows = -1 },
		"count ceiling":   func(m *metadata.FileMetaData) { m.NumRows = parquetdecode.MaxRows + 1 },
		"row group count": func(m *metadata.FileMetaData) { m.RowGroups[0].NumRows = 3 },
		"all counts too small": func(m *metadata.FileMetaData) {
			m.NumRows = 1
			m.RowGroups[0].NumRows = 1
			m.RowGroups[0].Columns[0].MetaData.NumValues = 1
		},
		"column count": func(m *metadata.FileMetaData) { m.RowGroups[0].Columns[0].MetaData.NumValues = 3 },
		"external file": func(m *metadata.FileMetaData) {
			s := "../must-not-be-opened.parquet"
			m.RowGroups[0].Columns[0].FilePath = &s
		},
		"chunk span":          func(m *metadata.FileMetaData) { m.RowGroups[0].Columns[0].MetaData.TotalCompressedSize = 999999 },
		"uncompressed budget": func(m *metadata.FileMetaData) { m.RowGroups[0].Columns[0].MetaData.TotalUncompressedSize = 9 << 20 },
		"offset":              func(m *metadata.FileMetaData) { m.RowGroups[0].Columns[0].MetaData.DataPageOffset = -1 },
		"row group ceiling": func(m *metadata.FileMetaData) {
			for len(m.RowGroups) <= parquetdecode.MaxRowGroups {
				m.RowGroups = append(m.RowGroups, m.RowGroups[0])
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) { reject(t, rewrite(t, testparquet.TwoRows(), change), policy()) })
	}
}

func TestRejectsGarbageMetadataAndCorruptPageWithMatchingHash(t *testing.T) {
	fixture(t)
	b := []byte("PAR1bad\x03\x00\x00\x00PAR1")
	reject(t, b, policy())
	b = testparquet.TwoRows()
	// Valid footer unchanged; destroy only first data page's Thrift header.
	b[4] = 0xff
	b[5] = 0xff
	reject(t, b, policy())
	b = testparquet.TwoRows()
	binary.LittleEndian.PutUint32(b[len(b)-8:], 0xffffffff)
	reject(t, b, policy())
}

func TestSchemaPolicyRejectsUnknownReorderedAndWrongPhysicalFields(t *testing.T) {
	fixture(t)
	for _, fields := range [][]parquetdecode.Field{
		nil,
		{{Name: "forbidden_customer_field", Type: parquetdecode.Int64}},
		{{Name: "synthetic_id", Type: parquetdecode.Bytes, MaxValueBytes: 8}},
		{{Name: "synthetic_id", Type: parquetdecode.Int64, Nullable: true}},
		{{Name: "synthetic_id", Type: parquetdecode.Int64}, {Name: "synthetic_id", Type: parquetdecode.Int64}},
		{{Name: "../path", Type: parquetdecode.Int64}},
		{{Name: "synthetic_id", Type: "float64"}},
		{{Name: "synthetic_id", Type: parquetdecode.Bytes, MaxValueBytes: 4097}},
	} {
		reject(t, testparquet.TwoRows(), fields)
	}
}

func TestCancellationReturnsZeroWithoutTouchingReader(t *testing.T) {
	fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, e := parquetdecode.Inspect(ctx, panicReader{}, 277, testparquet.TwoRowsSHA256, policy())
	if !errors.Is(e, parquetdecode.ErrUnavailable) || r != (parquetdecode.Result{}) {
		t.Fatal("cancel returned partial/success", r, e)
	}
}

type panicReader struct{}

func (panicReader) ReadAt([]byte, int64) (int, error) { panic("cancelled input must not read") }

func TestHashMismatchCannotBecomeDecodedObservation(t *testing.T) {
	fixture(t)
	b := testparquet.TwoRows()
	b[30] ^= 1
	r, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b), 277, testparquet.TwoRowsSHA256, policy())
	if !errors.Is(e, parquetdecode.ErrInvalid) || r != (parquetdecode.Result{}) {
		t.Fatal("hash mismatch parsed", r, e)
	}
}
