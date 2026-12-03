package parquetdecode_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/apache/arrow-go/v18/parquet"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/schema"
	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
)

type labSale struct {
	store, qty, oper, product int32
	id, coupon, price         int64
	net                       *int64
	when, es                  string
	deleted, cancelled        *string
}

func str(s string) *string   { return &s }
func integer(n int64) *int64 { return &n }
func labSales() []labSale {
	return []labSale{{101, 2, 2, 0, -3, 0, 525, integer(950), "2026-04-01 09:00:00", "S", str("N"), str("N")}, {101, 1, 3, -1, 7, 0, 0, integer(-9), "2026-04-01 09:00:01", "S", str("N"), str("N")}}
}
func soldMetadata() soldcore.SourceMetadata {
	names := []string{"filial_id", "movment_id", "numlanc", "data_hora", "quanti_uni", "preco_cad", "valor_tot", "oper", "E_S", "apagado", "cancelado", "produto_id"}
	types := []string{"int(11)", "bigint(20)", "bigint(20)", "datetime", "int(11)", "decimal(11,2)", "decimal(11,2)", "tinyint(4)", "char(1)", "char(1)", "char(1)", "int(11)"}
	m := soldcore.SourceMetadata{Database: "gerente", Table: "movment", PrimaryKey: []soldcore.SourceIndexColumn{{Index: "PRIMARY", NonUnique: 0, Ordinal: 1, Name: "filial_id"}, {Index: "PRIMARY", NonUnique: 0, Ordinal: 2, Name: "movment_id"}}}
	for i, n := range names {
		nullable := "NO"
		if i == 6 || i == 9 || i == 10 {
			nullable = "YES"
		}
		m.Columns = append(m.Columns, soldcore.SourceColumn{Name: n, SQLType: types[i], Nullable: nullable})
	}
	return m
}
func soldFile(t *testing.T, groups ...[]labSale) []byte {
	t.Helper()
	m := soldMetadata()
	var fields schema.FieldList
	for i, c := range m.Columns {
		name := c.Name
		if name == "E_S" {
			name = "e_s"
		}
		rep := parquet.Repetitions.Required
		if c.Nullable == "YES" {
			rep = parquet.Repetitions.Optional
		}
		typ := parquet.Types.Int32
		if i == 1 || i == 2 || i == 5 || i == 6 {
			typ = parquet.Types.Int64
		}
		if i == 3 || i == 8 || i == 9 || i == 10 {
			typ = parquet.Types.ByteArray
		}
		var n *schema.PrimitiveNode
		var e error
		if i == 5 || i == 6 {
			n, e = schema.NewPrimitiveNodeLogical(name, rep, schema.NewDecimalLogicalType(11, 2), typ, -1, -1)
		} else {
			n, e = schema.NewPrimitiveNode(name, rep, typ, -1, 0)
		}
		check(t, e)
		fields = append(fields, n)
	}
	var buf bytes.Buffer
	w, e := file.NewParquetWriterWithError(&buf, group(t, fields))
	check(t, e)
	for _, rows := range groups {
		rg, e := w.AppendRowGroupChecked()
		check(t, e)
		for i := range m.Columns {
			var small []int32
			var ints []int64
			var blobs []parquet.ByteArray
			var defs []int16
			for _, r := range rows {
				present := true
				if i == 6 {
					present = r.net != nil
				}
				if i == 9 {
					present = r.deleted != nil
				}
				if i == 10 {
					present = r.cancelled != nil
				}
				if m.Columns[i].Nullable == "YES" {
					d := int16(0)
					if present {
						d = 1
					}
					defs = append(defs, d)
				}
				if !present {
					continue
				}
				switch i {
				case 0:
					small = append(small, r.store)
				case 1:
					ints = append(ints, r.id)
				case 2:
					ints = append(ints, r.coupon)
				case 3:
					blobs = append(blobs, parquet.ByteArray(r.when))
				case 4:
					small = append(small, r.qty)
				case 5:
					ints = append(ints, r.price)
				case 6:
					ints = append(ints, *r.net)
				case 7:
					small = append(small, r.oper)
				case 8:
					blobs = append(blobs, parquet.ByteArray(r.es))
				case 9:
					blobs = append(blobs, parquet.ByteArray(*r.deleted))
				case 10:
					blobs = append(blobs, parquet.ByteArray(*r.cancelled))
				case 11:
					small = append(small, r.product)
				}
			}
			c, e := rg.NextColumn()
			check(t, e)
			switch v := c.(type) {
			case *file.Int32ColumnChunkWriter:
				_, e = v.WriteBatch(small, defs, nil)
			case *file.Int64ColumnChunkWriter:
				_, e = v.WriteBatch(ints, defs, nil)
			case *file.ByteArrayColumnChunkWriter:
				_, e = v.WriteBatch(blobs, defs, nil)
			default:
				t.Fatal("unexpected fixture column")
			}
			check(t, e)
			check(t, c.Close())
		}
		check(t, rg.Close())
	}
	check(t, w.Close())
	return buf.Bytes()
}
func TestPhysicalParquetValuesReachActualCanonicalMapperAndSummary(t *testing.T) {
	fixture(t)
	b := soldFile(t, labSales())
	got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
	if e != nil || len(got.Items) != 2 || got.Physical.Rows != 2 || len(got.Summary.Stores) != 1 || got.Version != parquetdecode.SoldLabVersion || got.SourceShapeSHA256 != "1d8041624061a515f31c63961c93c3179ec1a8657aa06b02f07a1959a47b077b" || got.TimeRulesSHA256 != "fa2ceb222f065c0289f3997ff0c54ba05a74a599b4522870fa86a96e24e18891" {
		t.Fatal("actual decode-to-map", got, e)
	}
	a := got.Items[0]
	s := got.Summary.Stores[0]
	if a.RowKey != "linxbig/movment/101/-3" || a.SaleKey != "linxbig/coupon/101/0" || a.ProductID != "linxbig/product/101/0" || a.SoldAt != "2026-04-01T12:00:00Z" || a.Gross != "10.5000" || a.Discount != "1.0000" || a.Net != "9.5000" || s.Net != "9.4100" || s.Quantity != "3.0000" || s.Discount != "1.0900" || s.Coupons != 1 || s.Cost != nil || s.CostStatus != "unvalidated" || got.Summary.Sellers[0].Seller != nil || got.Summary.Groups[0].Group != nil {
		t.Fatal("literal canonical values/NULLs/identity changed", got, e)
	}
}
