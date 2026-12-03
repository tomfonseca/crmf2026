package salesingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

func text(s string) *string { return &s }
func sourceRow(id string) rawsales.Row {
	return rawsales.FromCells([12]*string{text("4"), text(id), text("123"), text("2026-04-01 12:00:00"), text("2"), text("10.00"), text("18.00"), text("2"), text("S"), text("N"), text("N"), text("9")})
}
func wire(t *testing.T, rows []rawsales.Row) (batchmeta.Announcement, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := parquet.NewGenericWriter[rawsales.Row](&b, parquet.Compression(&zstd.Codec{}))
	if _, e := w.Write(rows); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	data := b.Bytes()
	hash := sha256.Sum256(data)
	return batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: "cold", SHA256: hex.EncodeToString(hash[:]), Size: int64(len(data)), RowCount: int64(len(rows)), WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "linxbig-sold-subset-v1"}, data
}
func TestDecodeSharedConnectorParquet(t *testing.T) {
	outside := sourceRow("3")
	outside.Cancelled = text("S")
	outside.Net = nil
	a, data := wire(t, []rawsales.Row{sourceRow("1"), sourceRow("2"), outside})
	d, e := Decode(context.Background(), 4, a, data)
	if e != nil {
		t.Fatal(e)
	}
	r := d.Report()
	if r.RawRows != 3 || r.SoldRows != 2 || r.UnmappedRows != 1 || r.Coverage != "not_established" {
		t.Fatalf("%+v", r)
	}
	day := r.Summary.Stores[0]
	if day.Net != "36.0000" || day.Gross != "40.0000" || day.Discount != "4.0000" || day.Quantity != "4.0000" || day.Coupons != 1 || day.Cost != nil || day.CostStatus != "unvalidated" {
		t.Fatalf("%+v", day)
	}
	if d.items[0].Seller != nil || d.items[0].Group != nil || d.rows[2].Net != nil {
		t.Fatal("unknown/null value manufactured")
	}
	r.Summary.Stores[0].Net = "0.0000"
	if d.Report().Summary.Stores[0].Net != "36.0000" {
		t.Fatal("report changed the immutable result")
	}
}
func TestInvalidBatchHasNoPartialResult(t *testing.T) {
	cases := map[string]func(*rawsales.Row){
		"wrong store":      func(r *rawsales.Row) { r.Filial = text("5") },
		"missing store":    func(r *rawsales.Row) { r.Filial = nil },
		"outside window":   func(r *rawsales.Row) { r.LocalTime = text("2026-04-02 12:00:00") },
		"invalid date":     func(r *rawsales.Row) { r.LocalTime = text("2026-02-30 12:00:00") },
		"missing sold net": func(r *rawsales.Row) { r.Net = nil },
		"missing product":  func(r *rawsales.Row) { r.Product = nil },
		"invalid product":  func(r *rawsales.Row) { r.Product = text("009") },
		"invalid amount":   func(r *rawsales.Row) { r.Net = text("18,00") },
		"oversized text":   func(r *rawsales.Row) { r.ES = text(string(bytes.Repeat([]byte{'S'}, 129))) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := sourceRow("2")
			change(&r)
			a, b := wire(t, []rawsales.Row{sourceRow("1"), r})
			d, e := Decode(context.Background(), 4, a, b)
			if e == nil || d.valid || len(d.items) != 0 || len(d.rows) != 0 {
				t.Fatalf("partial result on failure: %v", e)
			}
		})
	}
}
func TestMetadataCorruptionDuplicateAndCancellation(t *testing.T) {
	a, b := wire(t, []rawsales.Row{sourceRow("1")})
	checks := map[string]func(*batchmeta.Announcement, *[]byte){
		"hash":          func(a *batchmeta.Announcement, _ *[]byte) { a.SHA256 = string(bytes.Repeat([]byte{'0'}, 64)) },
		"size":          func(a *batchmeta.Announcement, _ *[]byte) { a.Size++ },
		"count":         func(a *batchmeta.Announcement, _ *[]byte) { a.RowCount++ },
		"stream":        func(a *batchmeta.Announcement, _ *[]byte) { a.Stream = "products" },
		"multiple days": func(a *batchmeta.Announcement, _ *[]byte) { a.WindowTo = "2026-04-02" },
		"truncated":     func(_ *batchmeta.Announcement, b *[]byte) { *b = (*b)[:len(*b)-1] },
	}
	for name, change := range checks {
		t.Run(name, func(t *testing.T) {
			aa, bb := a, append([]byte(nil), b...)
			change(&aa, &bb)
			d, e := Decode(context.Background(), 4, aa, bb)
			if e == nil || d.valid {
				t.Fatal("invalid accepted")
			}
		})
	}
	a, b = wire(t, []rawsales.Row{sourceRow("1"), sourceRow("1")})
	if _, e := Decode(context.Background(), 4, a, b); !errors.Is(e, ErrBatch) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Decode(ctx, 4, a, b); e == nil {
		t.Fatal("cancellation accepted")
	}
}
func TestEmptyCaptureAndWrongSchema(t *testing.T) {
	a, b := wire(t, []rawsales.Row{})
	d, e := Decode(context.Background(), 4, a, b)
	if e != nil || !d.valid || d.Report().RawRows != 0 {
		t.Fatal(e)
	}
	var buf bytes.Buffer
	w := parquet.NewGenericWriter[struct{ Unrelated string }](&buf)
	_, e = w.Write([]struct{ Unrelated string }{{"x"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	b = buf.Bytes()
	hash := sha256.Sum256(b)
	a.SHA256 = hex.EncodeToString(hash[:])
	a.Size = int64(len(b))
	a.RowCount = 1
	if _, e = Decode(context.Background(), 4, a, b); e == nil {
		t.Fatal("wrong schema accepted")
	}
}
