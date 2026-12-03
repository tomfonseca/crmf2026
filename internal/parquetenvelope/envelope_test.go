package parquetenvelope_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/crmf/crmf/internal/parquetenvelope"
	"github.com/crmf/crmf/internal/testparquet"
)

func TestSyntheticParquetEnvelope(t *testing.T) {
	data := testparquet.TwoRows()
	got, err := parquetenvelope.Inspect(context.Background(), bytes.NewReader(data), 277, testparquet.TwoRowsSHA256)
	if err != nil || got.Bytes != 277 || got.FooterBytes != 188 || got.SHA256 != testparquet.TwoRowsSHA256 {
		t.Fatalf("physical envelope: %+v %v", got, err)
	}
}
