package parquetdecode_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/metadata"
	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/testparquet"
)

func hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func rewrite(t *testing.T, b []byte, change func(*metadata.FileMetaData)) []byte {
	t.Helper()
	r, e := file.NewParquetReader(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := r.Close(); e != nil {
			t.Error(e)
		}
	}()
	md := r.MetaData()
	change(md)
	footer, e := md.Serialize(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	end := len(b) - 8 - int(binary.LittleEndian.Uint32(b[len(b)-8:]))
	out := append([]byte{}, b[:end]...)
	out = append(out, footer...)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(footer)))
	out = append(out, size[:]...)
	return append(out, []byte("PAR1")...)
}
func reject(t *testing.T, b []byte, fields []parquetdecode.Field) {
	t.Helper()
	got, e := parquetdecode.Inspect(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), fields)
	if !errors.Is(e, parquetdecode.ErrInvalid) || got != (parquetdecode.Result{}) {
		t.Fatalf("bad payload admitted/partial: %+v %v", got, e)
	}
}
func TestOverlappingRowGroupsCannotInflateDecodedCount(t *testing.T) {
	fixture(t)
	b := rewrite(t, testparquet.TwoRows(), func(md *metadata.FileMetaData) {
		md.NumRows = 4
		md.RowGroups = append(md.RowGroups, md.RowGroups[0])
	})
	reject(t, b, policy())
}

func TestExtraRowGroupColumnIsNotSilentlyIgnored(t *testing.T) {
	fixture(t)
	b := rewrite(t, testparquet.TwoRows(), func(md *metadata.FileMetaData) {
		md.RowGroups[0].Columns = append(md.RowGroups[0].Columns, md.RowGroups[0].Columns[0])
	})
	reject(t, b, policy())
}
