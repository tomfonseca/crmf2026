package parquetdecode_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/schema"
	"github.com/crmf/crmf/experiments/parquetdecode"
)

func decimalFile(t *testing.T, typ parquet.Type, precision, scale, width int, values any, defs []int16) []byte {
	t.Helper()
	rep := parquet.Repetitions.Required
	if defs != nil {
		rep = parquet.Repetitions.Optional
	}
	node, e := schema.NewPrimitiveNodeLogical("amount", rep, schema.NewDecimalLogicalType(int32(precision), int32(scale)), typ, width, -1)
	check(t, e)
	var b bytes.Buffer
	w, e := file.NewParquetWriterWithError(&b, group(t, schema.FieldList{node}))
	check(t, e)
	rg, e := w.AppendRowGroupChecked()
	check(t, e)
	c, e := rg.NextColumn()
	check(t, e)
	switch v := c.(type) {
	case *file.Int32ColumnChunkWriter:
		_, e = v.WriteBatch(values.([]int32), defs, nil)
	case *file.Int64ColumnChunkWriter:
		_, e = v.WriteBatch(values.([]int64), defs, nil)
	case *file.ByteArrayColumnChunkWriter:
		_, e = v.WriteBatch(values.([]parquet.ByteArray), defs, nil)
	case *file.FixedLenByteArrayColumnChunkWriter:
		_, e = v.WriteBatch(values.([]parquet.FixedLenByteArray), defs, nil)
	default:
		t.Fatal("unsupported synthetic fixture type")
	}
	check(t, e)
	check(t, c.Close())
	check(t, rg.Close())
	check(t, w.Close())
	return b.Bytes()
}
func inspectDecimal(t *testing.T, b []byte, f parquetdecode.Field, want int64) {
	t.Helper()
	got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), []parquetdecode.Field{f})
	if e != nil || got.Rows != want || got.Columns != 1 {
		t.Fatal("decoded decimal rows", got, e)
	}
}
func TestDecimalIntegersAreDecodedWithoutFloat(t *testing.T) {
	fixture(t)
	t.Run("int32", func(t *testing.T) {
		b := decimalFile(t, parquet.Types.Int32, 9, 4, -1, []int32{-999999999, -1, 0, 1, 999999999}, nil)
		inspectDecimal(t, b, parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalInt32, Precision: 9, Scale: 4}, 5)
	})
	t.Run("int64 beyond binary64 integer precision", func(t *testing.T) {
		b := decimalFile(t, parquet.Types.Int64, 18, 4, -1, []int64{-999999999999999999, -9007199254740993, -1, 0, 1, 9007199254740993, 999999999999999999}, nil)
		inspectDecimal(t, b, parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 18, Scale: 4}, 7)
	})
}
