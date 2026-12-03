package parquetdecode_test

import (
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/crmf/crmf/experiments/parquetdecode"
)

func TestDecimalBytesMagnitudeIsNotTrustedFromAnnotation(t *testing.T) {
	fixture(t)
	f := parquetdecode.Field{Name: "amount", Type: parquetdecode.DecimalBytes, Precision: 2, Scale: 1, MaxValueBytes: 16}
	// These REAL encoded pages contain unscaled +/-256, outside DECIMAL(2,1).
	// Matching schema/metadata/hash does not make the physical values valid.
	for _, b := range [][]byte{{1, 0}, {0xff, 0}, {0x80}, {}, {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}} {
		data := decimalFile(t, parquet.Types.ByteArray, 2, 1, -1, []parquet.ByteArray{b}, nil)
		reject(t, data, []parquetdecode.Field{f})
	}
}
