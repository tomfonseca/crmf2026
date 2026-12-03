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

func TestAllowedCodecsDecodeKnownPhysicalRows(t *testing.T) {
	fixture(t)
	for _, codec := range []compress.Compression{compress.Codecs.Uncompressed, compress.Codecs.Snappy, compress.Codecs.Gzip, compress.Codecs.Zstd} {
		t.Run(codec.String(), func(t *testing.T) {
			var b bytes.Buffer
			props := parquet.NewWriterProperties(parquet.WithCompression(codec))
			w, e := file.NewParquetWriterWithError(&b, group(t, schema.FieldList{primitive(t, "synthetic_id", parquet.Types.Int64, false)}), file.WithWriterProps(props))
			check(t, e)
			rg, e := w.AppendRowGroupChecked()
			check(t, e)
			c, e := rg.NextColumn()
			check(t, e)
			_, e = c.(*file.Int64ColumnChunkWriter).WriteBatch([]int64{11, 22}, nil, nil)
			check(t, e)
			check(t, c.Close())
			check(t, rg.Close())
			check(t, w.Close())
			got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b.Bytes()), int64(b.Len()), hash(b.Bytes()), policy())
			if e != nil || got.Rows != 2 || got.Columns != 1 {
				t.Fatal("codec physical row count", got, e)
			}
		})
	}
}
