package parquetdecode_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/apache/arrow-go/v18/parquet/metadata"
	"github.com/crmf/crmf/experiments/parquetdecode"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/storetime"
	"github.com/crmf/crmf/internal/testparquet"
)

func mappingFails(t *testing.T, b []byte, cause error) {
	t.Helper()
	got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
	if !errors.Is(e, cause) || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("decode/map error lost class or returned partial canonical values", e)
	}
}
func TestMappingInvalidOrUnsupportedLateRowNeverReturnsPartialCanonicalItems(t *testing.T) {
	fixture(t)
	for _, tt := range []struct {
		name   string
		change func([]labSale)
		cause  error
	}{
		{"NULL net", func(r []labSale) { r[1].net = nil }, soldcore.ErrSource},
		{"NULL cancellation", func(r []labSale) { r[1].cancelled = nil }, soldcore.ErrOutsideProfile},
		{"cancelled", func(r []labSale) { r[1].cancelled = str("S") }, soldcore.ErrOutsideProfile},
		{"unclassified return", func(r []labSale) { r[1].oper = 7 }, soldcore.ErrOutsideProfile},
		{"int8 overflow", func(r []labSale) { r[1].oper = 128 }, soldcore.ErrValues},
		{"foreign store", func(r []labSale) { r[1].store = 102 }, soldcore.ErrStore},
		{"lowercase flag", func(r []labSale) { r[1].es = "s" }, soldcore.ErrOutsideProfile},
		{"gap", func(r []labSale) { r[1].when = "2018-11-04 00:30:00" }, storetime.ErrNonexistent},
		{"fold", func(r []labSale) { r[1].when = "2018-02-17 23:30:00" }, storetime.ErrAmbiguous},
		{"duplicate source PK", func(r []labSale) { r[1].id = r[0].id }, salesbatch.ErrInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := labSales()
			tt.change(r)
			b := soldFile(t, r)
			got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
			if !errors.Is(e, parquetdecode.ErrMapping) || !errors.Is(e, tt.cause) || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
				t.Fatal("partial or incorrectly classified canonical mapping", e)
			}
		})
	}
}
func TestMappingBatchAndRowGroupEdgesKeepValuesAndNullablePositions(t *testing.T) {
	fixture(t)
	r := make([]labSale, 129)
	for i := range r {
		r[i] = labSales()[0]
		r[i].id = int64(i)
	}
	b := soldFile(t, r[:128], r[128:])
	got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
	if e != nil || len(got.Items) != 129 || got.Physical.RowGroups != 2 || got.Summary.Stores[0].Net != "1225.5000" || got.Summary.Stores[0].Coupons != 1 {
		t.Fatal("group/batch value association", e)
	}
	// Independent error ordering detects accidentally compacting optional values:
	// NULL net is on the FIRST row, while the foreign binding is after batch128.
	// Compaction that shifts the NULL to the tail would incorrectly reach ErrStore.
	r[0].net = nil
	r[128].store = 102
	mappingFails(t, soldFile(t, r), soldcore.ErrSource)
	r[0].net = integer(950)
	r[0].deleted = nil
	mappingFails(t, soldFile(t, r), soldcore.ErrOutsideProfile)
}
func TestMappingExactSignedExtremesAndCivilDateNotUTCDate(t *testing.T) {
	fixture(t)
	r := labSales()[:1]
	r[0].id = math.MinInt64
	r[0].coupon = math.MaxInt64
	r[0].product = math.MinInt32
	r[0].when = "2026-04-30 23:59:59"
	r[0].qty = -1
	r[0].price = 525
	r[0].net = integer(-525)
	b := soldFile(t, r)
	got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
	if e != nil || got.Items[0].RowKey != "linxbig/movment/101/-9223372036854775808" || got.Items[0].SaleKey != "linxbig/coupon/101/9223372036854775807" || got.Items[0].ProductID != "linxbig/product/101/-2147483648" || got.Items[0].Day != "2026-04-30" || got.Items[0].SoldAt != "2026-05-01T02:59:59Z" || got.Items[0].Status != "sold" || got.Items[0].Gross != "-5.2500" || got.Items[0].Net != "-5.2500" {
		t.Fatal("signed exact identity/value or date corrupted", e)
	}
}
func TestMappingRowPrecisionAndCanonicalAggregateBoundsRejectWithoutPartialOutput(t *testing.T) {
	fixture(t)
	r := labSales()
	r[0].price = 100000000000
	mappingFails(t, soldFile(t, r), parquetdecode.ErrInvalid)
	many := make([]labSale, 5001)
	for i := range many {
		many[i] = labSales()[0]
		many[i].id = int64(i)
	}
	mappingFails(t, soldFile(t, many), parquetdecode.ErrInvalid)
	b := soldFile(t, many[:5000])
	valid, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), hash(b), 101, "America/Sao_Paulo", soldMetadata())
	if e != nil || len(valid.Items) != 5000 || valid.Summary.Stores[0].Net != "47500.0000" || valid.Summary.Stores[0].Coupons != 1 {
		t.Fatal("exact candidate row ceiling or shared coupons", e)
	}
	overflow := make([]labSale, 11)
	for i := range overflow {
		overflow[i] = labSales()[0]
		overflow[i].id = int64(i)
		overflow[i].qty = 1
		overflow[i].price = 99999999999
		overflow[i].net = integer(99999999999)
	}
	mappingFails(t, soldFile(t, overflow), salesbatch.ErrInvalid)
	mappingFails(t, soldFile(t), parquetdecode.ErrMapping)
}
func TestMappingPhysicalFailuresIncludingLateGroupReturnZero(t *testing.T) {
	fixture(t)
	mappingFails(t, testparquet.TwoRows(), parquetdecode.ErrInvalid)
	rows := labSales()
	b := soldFile(t, rows[:1], rows[1:])
	b = rewrite(t, b, func(m *metadata.FileMetaData) { m.RowGroups[1].Columns[11].MetaData.NumValues++ })
	mappingFails(t, b, parquetdecode.ErrInvalid)
	b = soldFile(t, labSales())
	b[4] = 0xff
	b[5] = 0xff
	mappingFails(t, b, parquetdecode.ErrInvalid)
	b = soldFile(t, labSales())
	got, e := parquetdecode.MapLinxSold(context.Background(), bytes.NewReader(b), int64(len(b)), testparquet.TwoRowsSHA256, 101, "America/Sao_Paulo", soldMetadata())
	if e != parquetdecode.ErrInvalid || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("wrong digest admitted", e)
	}
}

func TestMappingAlsoRefusesUnisolatedAndWrongResourceProcessesBeforeReading(t *testing.T) {
	if os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") == "1" && os.Getenv("CRMF_PARQUET_EXPECT_REJECT") != "1" {
		t.Skip("negative isolation profile only")
	}
	got, e := parquetdecode.MapLinxSold(context.Background(), panicReader{}, 277, testparquet.TwoRowsSHA256, 101, "America/Sao_Paulo", soldMetadata())
	if e != parquetdecode.ErrUnavailable || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("mapping bypassed decoder isolation", e)
	}
}
func TestMappingReadErrorsRemainUnavailableNotMappingOrPartialSuccess(t *testing.T) {
	fixture(t)
	r := &failedAfterEnvelope{}
	got, e := parquetdecode.MapLinxSold(context.Background(), r, 277, testparquet.TwoRowsSHA256, 101, "America/Sao_Paulo", soldMetadata())
	if e != parquetdecode.ErrUnavailable || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("mapping leaked IO details or partial result", e)
	}
}

func TestMappingMetadataAndIsolationContextFailuresPrecedePayloadIO(t *testing.T) {
	fixture(t)
	m := soldMetadata()
	m.Columns[11].Nullable = "YES"
	probe := new(decimalReadProbe)
	got, e := parquetdecode.MapLinxSold(context.Background(), probe, 100, "irrelevant", 101, "America/Sao_Paulo", m)
	if !errors.Is(e, parquetdecode.ErrMapping) || probe.calls != 0 || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("invalid trusted declaration caused IO", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, e = parquetdecode.MapLinxSold(ctx, probe, 100, "irrelevant", 101, "America/Sao_Paulo", soldMetadata())
	if e != parquetdecode.ErrUnavailable || probe.calls != 0 || !reflect.DeepEqual(got, parquetdecode.MappedSales{}) {
		t.Fatal("canceled mapping read source", e)
	}
}
