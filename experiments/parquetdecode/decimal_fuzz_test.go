package parquetdecode_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/crmf/crmf/experiments/parquetdecode"
)

func FuzzDecimalSignedMagnitudeThroughActualParquet(f *testing.F) {
	if os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") != "1" {
		f.Skip("isolated decimal experiment not requested")
	}
	for _, n := range []int64{0, 1, -1, 99, -99, 100, -100, 9007199254740993, -9007199254740993, 999999999999999999, 1000000000000000000, -9223372036854775808} {
		f.Add(n, uint8(2), uint8(1), false)
		f.Add(n, uint8(17), uint8(4), true)
	}
	f.Fuzz(func(t *testing.T, n int64, p, s uint8, fixed bool) {
		precision := int(p%38) + 1
		scale := int(s) % (precision + 1)
		var raw [16]byte
		if n < 0 {
			for i := range raw {
				raw[i] = 0xff
			}
		}
		binary.BigEndian.PutUint64(raw[8:], uint64(n))
		typ := parquet.Types.ByteArray
		width := -1
		var values any = []parquet.ByteArray{raw[:]}
		field := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: precision, Scale: scale, MaxValueBytes: 16}
		if fixed {
			typ = parquet.Types.FixedLenByteArray
			width = 16
			values = []parquet.FixedLenByteArray{raw[:]}
			field.Type = parquetdecode.DecimalFixed
			field.TypeLength = 16
			field.MaxValueBytes = 0
		}
		b := decimalFile(t, typ, precision, scale, width, values, nil)
		got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), []parquetdecode.Field{field})
		// Independent oracle uses DECIMAL STRING DIGIT COUNT, not the implementation's
		// big.Int/binary comparison. Covers both signs and signed-min without Abs(int64).
		valid := len(strings.TrimPrefix(strconv.FormatInt(n, 10), "-")) <= precision
		if valid {
			if e != nil || got.Rows != 1 {
				t.Fatal("valid signed decimal rejected", e)
			}
		} else if e != parquetdecode.ErrInvalid || got != (parquetdecode.Result{}) {
			t.Fatal("overprecision decimal admitted or partial")
		}
	})
}
