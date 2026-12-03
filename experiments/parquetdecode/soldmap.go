package parquetdecode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/salesbatch"
)

const SoldLabVersion = "linxbig-parquet-sold-lab/v1"

var ErrMapping = errors.New("experimental Linx Parquet mapping failed; preserve original raw")

// MappedSales is all-or-error, bounded by MaxItems. Not an ingestion receipt,
// source-generation seal, catalog resolution or authority to apply/delete facts.
type MappedSales struct {
	Version, SourceShapeSHA256, TimeRulesSHA256 string
	Physical                                    Result
	Items                                       []salesbatch.Item
	Summary                                     salesbatch.Summary
}

// MapLinxSold is a SYNTHETIC LAB binding, NOT the approved source/wire contract.
// Expected filial/timezone/catalog declaration come from trusted configuration,
// never a payload. The fixed flat profile uses plain integers/bytes and INT64
// DECIMAL(11,2). Explicit wire e_s -> source E_S is the ONLY name translation.
// External decoder isolation remains mandatory. Any invalid/unsupported row,
// duplicate, context/read/close failure returns ZERO, never partial Items or an
// empty successful mapping. Caller keeps immutable raw on every failure; no I/O
// paths, persistence, quarantine side effects, retries or runtime activation here.
func MapLinxSold(ctx context.Context, src io.ReaderAt, size int64, hash string, expectedFilial int32, timezone string, metadata soldcore.SourceMetadata) (out MappedSales, err error) {
	defer func() {
		if recover() != nil {
			out = MappedSales{}
			err = ErrInvalid
		}
	}()
	if ctx.Err() != nil || !isolatedWorker() {
		return MappedSales{}, ErrUnavailable
	}
	mapper, e := soldmap.New(expectedFilial, timezone, metadata)
	if e != nil {
		return MappedSales{}, fmt.Errorf("%w: %w", ErrMapping, e)
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	defer func() {
		if bounded.Err() != nil {
			out = MappedSales{}
			err = ErrUnavailable
		}
	}()
	fields := soldLabFields()
	collector := &rowCollector{}
	physical, e := inspect(bounded, src, size, hash, fields, salesbatch.MaxItems, collector)
	if e != nil {
		return MappedSales{}, e
	}
	if physical.Rows == 0 {
		return MappedSales{}, fmt.Errorf("%w: empty physical input is not known zero sales", ErrMapping)
	}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Name
	}
	names[8] = "E_S"
	result := MappedSales{Version: SoldLabVersion, Physical: physical, Items: make([]salesbatch.Item, 0, len(collector.rows))}
	for _, values := range collector.rows {
		if bounded.Err() != nil {
			return MappedSales{}, ErrUnavailable
		}
		mapped, e := mapper.MapValues(names, values)
		if e != nil {
			return MappedSales{}, fmt.Errorf("%w: %w", ErrMapping, e)
		}
		result.Items = append(result.Items, mapped.Item)
		result.SourceShapeSHA256 = mapped.SourceShapeSHA256
		result.TimeRulesSHA256 = mapped.TimeRulesSHA256
	}
	summary, e := salesbatch.Summarize(result.Items)
	if e != nil {
		return MappedSales{}, fmt.Errorf("%w: %w", ErrMapping, e)
	}
	result.Summary = summary
	return result, nil
}

func soldLabFields() []Field {
	return []Field{
		{Name: "filial_id", Type: Int32}, {Name: "movment_id", Type: Int64}, {Name: "numlanc", Type: Int64},
		{Name: "data_hora", Type: Bytes, MaxValueBytes: 19}, {Name: "quanti_uni", Type: Int32},
		{Name: "preco_cad", Type: DecimalInt64, Precision: 11, Scale: 2}, {Name: "valor_tot", Type: DecimalInt64, Precision: 11, Scale: 2, Nullable: true},
		{Name: "oper", Type: Int32}, {Name: "e_s", Type: Bytes, MaxValueBytes: 4}, {Name: "apagado", Type: Bytes, MaxValueBytes: 4, Nullable: true}, {Name: "cancelado", Type: Bytes, MaxValueBytes: 4, Nullable: true}, {Name: "produto_id", Type: Int32},
	}
}

// Cells are owned strings, never Arrow scratch slices. NULL is nil, not "NULL"
// or zero. Fixed per-call text budget complements row/cell/cgroup bounds.
type rowCollector struct {
	rows      [][]*string
	textBytes int
}

func (c *rowCollector) addRows(n, columns int) error {
	if n < 0 || n > salesbatch.MaxItems-len(c.rows) || columns != 12 {
		return ErrInvalid
	}
	for range n {
		c.rows = append(c.rows, make([]*string, columns))
	}
	return nil
}
func (c *rowCollector) put(row, column int, value string, present bool) error {
	if row < 0 || row >= len(c.rows) || column < 0 || column >= len(c.rows[row]) || len(value) > (1<<20)-c.textBytes {
		return ErrInvalid
	}
	if present {
		c.textBytes += len(value)
		c.rows[row][column] = &value
	}
	return nil
}
func scaledInteger(n int64, scale int) string {
	raw := strconv.FormatInt(n, 10)
	negative := strings.HasPrefix(raw, "-")
	if negative {
		raw = raw[1:]
	}
	if scale > 0 {
		if len(raw) <= scale {
			raw = strings.Repeat("0", scale+1-len(raw)) + raw
		}
		raw = raw[:len(raw)-scale] + "." + raw[len(raw)-scale:]
	}
	if negative {
		return "-" + raw
	}
	return raw
}
