package parquetdecode_test

import (
	"context"
	"encoding/hex"
	"io"
	"math"
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/testparquet"
)

func TestDecimalIntegerBoundsIncludeSignedMinWithoutNegationOverflow(t *testing.T) {
	fixture(t)
	for _, n := range []int64{math.MinInt64, math.MaxInt64, -1000000000000000000, 1000000000000000000} {
		b := decimalFile(t, parquet.Types.Int64, 18, 4, -1, []int64{n}, nil)
		reject(t, b, []parquetdecode.Field{{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 18, Scale: 4}})
	}
	for _, n := range []int32{math.MinInt32, math.MaxInt32, -1000000000, 1000000000} {
		b := decimalFile(t, parquet.Types.Int32, 9, 0, -1, []int32{n}, nil)
		reject(t, b, []parquetdecode.Field{{Name: "amount", Type: parquetdecode.DecimalInt32, Precision: 9}})
	}
}

func TestDecimalBinarySignedBigEndianAndPrecision38(t *testing.T) {
	fixture(t)
	// Literal vectors independently computed with Python int.to_bytes(signed=True).
	const positiveMax = "4b3b4ca85a86c47a098a223fffffffff"
	const negativeMax = "b4c4b357a5793b85f675ddc000000001"
	const positiveOverflow = "4b3b4ca85a86c47a098a224000000000"
	const negativeOverflow = "b4c4b357a5793b85f675ddc000000000"
	decode := func(s string) []byte { b, e := hex.DecodeString(s); check(t, e); return b }
	for _, fixed := range []bool{false, true} {
		typ := parquet.Types.ByteArray
		f := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 38, Scale: 18, MaxValueBytes: 16}
		width := -1
		if fixed {
			typ = parquet.Types.FixedLenByteArray
			f.Type = parquetdecode.DecimalFixed
			f.MaxValueBytes = 0
			f.TypeLength = 16
			width = 16
		}
		for _, tt := range []struct {
			raw   string
			valid bool
		}{{positiveMax, true}, {negativeMax, true}, {positiveOverflow, false}, {negativeOverflow, false}} {
			var values any = []parquet.ByteArray{decode(tt.raw)}
			if fixed {
				values = []parquet.FixedLenByteArray{decode(tt.raw)}
			}
			b := decimalFile(t, typ, 38, 18, width, values, nil)
			if tt.valid {
				inspectDecimal(t, b, f, 1)
			} else {
				reject(t, b, []parquetdecode.Field{f})
			}
		}
	}
	f := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 3, Scale: 3, MaxValueBytes: 16}
	b := decimalFile(t, parquet.Types.ByteArray, 3, 3, -1, []parquet.ByteArray{{0}, {1}, {0xff}, {0, 0x80}, {0xff, 0x80}, {3, 0xe7}, {0xfc, 0x19}}, nil)
	inspectDecimal(t, b, f, 7)
	// Minimal fixed-width encoding, including negative zero-boundary neighbours.
	f = parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalFixed, Precision: 2, Scale: 1, TypeLength: 1}
	b = decimalFile(t, parquet.Types.FixedLenByteArray, 2, 1, 1, []parquet.FixedLenByteArray{{0}, {1}, {0xff}, {99}, {0x9d}}, nil)
	inspectDecimal(t, b, f, 5)
	b = decimalFile(t, parquet.Types.FixedLenByteArray, 2, 1, 1, []parquet.FixedLenByteArray{{0x80}}, nil)
	reject(t, b, []parquetdecode.Field{f})
}

func TestDecimalPolicyAndLogicalAnnotationMustExactlyAgree(t *testing.T) {
	fixture(t)
	f := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 14, Scale: 4}
	b := decimalFile(t, parquet.Types.Int64, 14, 4, -1, []int64{1234}, nil)
	for _, bad := range []parquetdecode.Field{
		{Name: "amount", Type: parquetdecode.Int64},
		{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 13, Scale: 4},
		{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 14, Scale: 3},
		{Name: "amount", Type: parquetdecode.DecimalInt32, Precision: 9, Scale: 4},
	} {
		reject(t, b, []parquetdecode.Field{bad})
	}
	// Metadata-only policy errors must be rejected BEFORE touching any reader.
	for _, bad := range []parquetdecode.Field{
		{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 19},
		{Name: "amount", Type: parquetdecode.DecimalInt32, Precision: 10},
		{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 39, MaxValueBytes: 16},
		{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 38, Scale: 39, MaxValueBytes: 16},
		{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 38, MaxValueBytes: 17},
		{Name: "amount", Type: parquetdecode.DecimalFixed, Precision: 3, TypeLength: 1},
		{Name: "amount", Type: parquetdecode.DecimalFixed, Precision: 38, TypeLength: 17},
		{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 18, Scale: -1},
		{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 18, TypeLength: 1},
		{Name: "amount", Type: parquetdecode.Int64, Precision: 1},
		{Name: "amount", Type: parquetdecode.Bytes, MaxValueBytes: 16, TypeLength: 1},
	} {
		probe := new(decimalReadProbe)
		got, e := parquetdecode.Inspect(context.Background(), probe, int64(len(b)), hash(b), []parquetdecode.Field{bad})
		if e != parquetdecode.ErrInvalid || got != (parquetdecode.Result{}) || probe.calls != 0 {
			t.Fatal("invalid policy caused I/O or partial result", got, e)
		}
	}
	// No hidden promotion of raw unannotated integers to currency.
	f.Name = "synthetic_id"
	reject(t, testparquet.TwoRows(), []parquetdecode.Field{f})
	b = decimalFile(t, parquet.Types.FixedLenByteArray, 2, 1, 2, []parquet.FixedLenByteArray{{0, 1}}, nil)
	reject(t, b, []parquetdecode.Field{{Name: "amount", Type: parquetdecode.DecimalFixed, Precision: 2, Scale: 1, TypeLength: 1}})
}

type decimalReadProbe struct{ calls int }

func (p *decimalReadProbe) ReadAt(_ []byte, _ int64) (int, error) {
	p.calls++
	return 0, io.ErrUnexpectedEOF
}

func TestDecimalNullableBatchEdgesAndAllNullsArePhysicalRows(t *testing.T) {
	fixture(t)
	defs := make([]int16, 129)
	var values []int64
	for i := range defs {
		if i%2 == 1 {
			defs[i] = 1
			values = append(values, -1)
		}
	}
	f := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalInt64, Precision: 14, Scale: 4, Nullable: true}
	b := decimalFile(t, parquet.Types.Int64, 14, 4, -1, values, defs)
	inspectDecimal(t, b, f, 129)
	b = decimalFile(t, parquet.Types.Int64, 14, 4, -1, []int64{}, []int16{0, 0})
	inspectDecimal(t, b, f, 2)
	// Nulls are not transformed to known amounts: this interface exposes NO values,
	// sums, CMV, normalized scale or canonical amounts in its Result at all.
}
