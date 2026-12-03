package parquetdecode_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/testparquet"
)

func fixture(t *testing.T) {
	t.Helper()
	if os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") != "1" {
		t.Skip("isolated decoder experiment not requested")
	}
}
func policy() []parquetdecode.Field {
	return []parquetdecode.Field{{Name: "synthetic_id", Type: parquetdecode.Int64}}
}

func TestActuallyDecodesTheSyntheticColumn(t *testing.T) {
	fixture(t)
	got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(testparquet.TwoRows()), 277, testparquet.TwoRowsSHA256, policy())
	if e != nil || got.Rows != 2 || got.Columns != 1 || got.RowGroups != 1 || got.Bytes != 277 {
		t.Fatalf("physical decode: %+v %v", got, e)
	}
}
