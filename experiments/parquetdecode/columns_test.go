package parquetdecode_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/compress"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/schema"
	"github.com/crmf/crmf/experiments/parquetdecode"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func primitive(t *testing.T, name string, typ parquet.Type, optional bool) *schema.PrimitiveNode {
	t.Helper()
	rep := parquet.Repetitions.Required
	if optional {
		rep = parquet.Repetitions.Optional
	}
	n, e := schema.NewPrimitiveNode(name, rep, typ, -1, 0)
	check(t, e)
	return n
}
func group(t *testing.T, fields schema.FieldList) *schema.GroupNode {
	t.Helper()
	n, e := schema.NewGroupNode("synthetic", parquet.Repetitions.Required, fields, -1)
	check(t, e)
	return n
}

func TestDecodesAllSupportedPhysicalTypesNullsAndBatchEdges(t *testing.T) {
	fixture(t)
	root := group(t, schema.FieldList{primitive(t, "synthetic_id", parquet.Types.Int64, false), primitive(t, "code", parquet.Types.Int32, false), primitive(t, "active", parquet.Types.Boolean, false), primitive(t, "note", parquet.Types.ByteArray, true)})
	var b bytes.Buffer
	w, e := file.NewParquetWriterWithError(&b, root)
	check(t, e)
	for range 2 {
		rg, e := w.AppendRowGroupChecked()
		check(t, e)
		ids := make([]int64, 129)
		codes := make([]int32, 129)
		flags := make([]bool, 129)
		defs := make([]int16, 129)
		var values []parquet.ByteArray
		for i := range ids {
			ids[i] = int64(i + 1)
			codes[i] = 7
			flags[i] = i%2 == 0
			if i%2 == 1 {
				defs[i] = 1
				values = append(values, parquet.ByteArray("ok"))
			}
		}
		c, e := rg.NextColumn()
		check(t, e)
		_, e = c.(*file.Int64ColumnChunkWriter).WriteBatch(ids, nil, nil)
		check(t, e)
		check(t, c.Close())
		c, e = rg.NextColumn()
		check(t, e)
		_, e = c.(*file.Int32ColumnChunkWriter).WriteBatch(codes, nil, nil)
		check(t, e)
		check(t, c.Close())
		c, e = rg.NextColumn()
		check(t, e)
		_, e = c.(*file.BooleanColumnChunkWriter).WriteBatch(flags, nil, nil)
		check(t, e)
		check(t, c.Close())
		c, e = rg.NextColumn()
		check(t, e)
		_, e = c.(*file.ByteArrayColumnChunkWriter).WriteBatch(values, defs, nil)
		check(t, e)
		check(t, c.Close())
		check(t, rg.Close())
	}
	check(t, w.Close())
	policy := []parquetdecode.Field{{Name: "synthetic_id", Type: parquetdecode.Int64}, {Name: "code", Type: parquetdecode.Int32}, {Name: "active", Type: parquetdecode.Boolean}, {Name: "note", Type: parquetdecode.Bytes, Nullable: true, MaxValueBytes: 8}}
	got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), hash(b.Bytes()), policy)
	if e != nil || got.Rows != 258 || got.Columns != 4 || got.RowGroups != 2 {
		t.Fatal("actual multi-column decode/null/batch counts", got, e)
	}
	// Repeated identifiers across groups remain valid PHYSICAL rows. This is NOT
	// business-key deduplication or a declaration of complete mapped sales.
	policy[3].MaxValueBytes = 1
	reject(t, b.Bytes(), policy)
	policy[0], policy[1] = policy[1], policy[0]
	reject(t, b.Bytes(), policy)
}

func TestEmptyFileCountsZeroPhysicalRowsNotBusinessCoverage(t *testing.T) {
	fixture(t)
	var b bytes.Buffer
	w, e := file.NewParquetWriterWithError(&b, group(t, schema.FieldList{primitive(t, "synthetic_id", parquet.Types.Int64, false)}))
	check(t, e)
	check(t, w.Close())
	got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), hash(b.Bytes()), policy())
	if e != nil || got.Rows != 0 || got.RowGroups != 0 || got.Columns != 1 {
		t.Fatal("empty physical Parquet decode", got, e)
	}
}

func TestCompressedAndUncompressedPageBudgets(t *testing.T) {
	fixture(t)
	t.Run("uncompressed page larger than compressed-body ceiling", func(t *testing.T) {
		var b bytes.Buffer
		props := parquet.NewWriterProperties(parquet.WithDictionaryDefault(false), parquet.WithDataPageSize(2<<20))
		w, e := file.NewParquetWriterWithError(&b, group(t, schema.FieldList{primitive(t, "synthetic_id", parquet.Types.Int64, false)}), file.WithWriterProps(props))
		check(t, e)
		rg, e := w.AppendRowGroupChecked()
		check(t, e)
		c, e := rg.NextColumn()
		check(t, e)
		values := make([]int64, 140000)
		for i := range values {
			values[i] = int64(i)
		}
		_, e = c.(*file.Int64ColumnChunkWriter).WriteBatch(values, nil, nil)
		check(t, e)
		check(t, c.Close())
		check(t, rg.Close())
		check(t, w.Close())
		reject(t, b.Bytes(), policy())
	})
	t.Run("small gzip body oversized decoded page", func(t *testing.T) {
		var b bytes.Buffer
		props := parquet.NewWriterProperties(parquet.WithDictionaryDefault(false), parquet.WithCompression(compress.Codecs.Gzip), parquet.WithDataPageSize(8<<20))
		w, e := file.NewParquetWriterWithError(&b, group(t, schema.FieldList{primitive(t, "note", parquet.Types.ByteArray, false)}), file.WithWriterProps(props))
		check(t, e)
		rg, e := w.AppendRowGroupChecked()
		check(t, e)
		c, e := rg.NextColumn()
		check(t, e)
		value := bytes.Repeat([]byte("x"), 3000)
		values := make([]parquet.ByteArray, 2000)
		for i := range values {
			values[i] = value
		}
		_, e = c.(*file.ByteArrayColumnChunkWriter).WriteBatch(values, nil, nil)
		check(t, e)
		check(t, c.Close())
		check(t, rg.Close())
		check(t, w.Close())
		if b.Len() >= 1<<20 {
			t.Fatal("fixture did not produce a small compressed body")
		}
		reject(t, b.Bytes(), []parquetdecode.Field{{Name: "note", Type: parquetdecode.Bytes, MaxValueBytes: 4096}})
	})
}
