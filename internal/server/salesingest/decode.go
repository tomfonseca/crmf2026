// Package salesingest connects the existing bounded connector projection to
// the tenant sales read model. This prototype only maps the confirmed sold
// subset; unsupported rows are retained, never reported as complete coverage.
package salesingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"

	candidate "github.com/crmf/crmf/connectors/linxbig/sold-subset/v1"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/parquetenvelope"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/internal/storetime"
	"github.com/parquet-go/parquet-go"
)

var ErrBatch = errors.New("sales prototype batch invalid; preserve original bytes")
var ErrConflict = errors.New("sales prototype batch overlaps or conflicts; preserve original batches")

// Decoded has no caller-mutable rows. The filial must be supplied from the
// server's configured store binding, not inferred from an uploaded row.
type Decoded struct {
	announcement batchmeta.Announcement
	filial       int32
	rows         []rawsales.Row
	items        []salesbatch.Item
	summary      salesbatch.Summary
	valid        bool
}
type Report struct {
	RawRows      int                `json:"raw_rows"`
	SoldRows     int                `json:"sold_rows"`
	UnmappedRows int                `json:"unmapped_rows"`
	Summary      salesbatch.Summary `json:"summary"`
	Coverage     string             `json:"coverage"`
}

func (d Decoded) Report() Report {
	summary, _ := salesbatch.Summarize(d.items)
	return Report{len(d.rows), len(d.items), len(d.rows) - len(d.items), summary, "not_established"}
}

// Decode checks exact framing/digest/schema/count, the configured filial and
// local-day window before mapping. It returns no partial result on failure.
func Decode(ctx context.Context, filial int32, a batchmeta.Announcement, data []byte) (out Decoded, err error) {
	defer func() {
		if recover() != nil {
			out = Decoded{}
			err = ErrBatch
		}
	}()
	if ctx.Err() != nil || int64(len(data)) != a.Size || a.Size > rawsales.MaxFileBytes || a.RowCount > rawsales.MaxRows {
		return out, ErrBatch
	}
	encoded, e := json.Marshal(a)
	if e != nil {
		return out, ErrBatch
	}
	if _, e = batchmeta.Decode(bytes.NewReader(encoded)); e != nil || a.WindowFrom != a.WindowTo {
		return out, ErrBatch
	}
	r := bytes.NewReader(data)
	if _, e = parquetenvelope.Inspect(ctx, r, a.Size, a.SHA256); e != nil {
		return out, ErrBatch
	}
	f, e := parquet.OpenFile(r, a.Size)
	if e != nil || f.NumRows() != a.RowCount || f.Schema().String() != parquet.SchemaOf(rawsales.Row{}).String() {
		return out, ErrBatch
	}
	metadata, e := candidate.Metadata()
	if e != nil {
		return out, ErrBatch
	}
	mapper, e := soldmap.New(filial, "America/Sao_Paulo", metadata)
	if e != nil {
		return out, ErrBatch
	}
	clock, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		return out, ErrBatch
	}
	names := make([]string, len(metadata.Columns))
	for i, c := range metadata.Columns {
		names[i] = c.Name
	}
	reader := parquet.NewGenericReader[rawsales.Row](f)
	defer func() {
		if reader.Close() != nil {
			out = Decoded{}
			err = ErrBatch
		}
	}()
	result := Decoded{announcement: a, filial: filial, rows: make([]rawsales.Row, 0, a.RowCount), items: []salesbatch.Item{}}
	seen := map[string]bool{}
	for {
		if ctx.Err() != nil {
			return Decoded{}, ctx.Err()
		}
		var one [1]rawsales.Row
		n, re := reader.Read(one[:])
		if re != nil && !errors.Is(re, io.EOF) {
			return Decoded{}, ErrBatch
		}
		if n == 0 {
			if !errors.Is(re, io.EOF) {
				return Decoded{}, ErrBatch
			}
			break
		}
		if len(result.rows) >= rawsales.MaxRows {
			return Decoded{}, ErrBatch
		}
		row := one[0]
		cells := row.Cells()
		for _, v := range cells {
			if v != nil && (len(*v) > 128 || !utf8.ValidString(*v)) {
				return Decoded{}, ErrBatch
			}
		}
		if row.LocalTime == nil || row.Movement == nil || row.Product == nil {
			return Decoded{}, ErrBatch
		}
		when, e := clock.Resolve(*row.LocalTime)
		if e != nil || when.BusinessDate < a.WindowFrom || when.BusinessDate > a.WindowTo {
			return Decoded{}, ErrBatch
		}
		movement, e := strconv.ParseInt(*row.Movement, 10, 64)
		if e != nil || strconv.FormatInt(movement, 10) != *row.Movement {
			return Decoded{}, ErrBatch
		}
		product, e := strconv.ParseInt(*row.Product, 10, 32)
		if e != nil || strconv.FormatInt(product, 10) != *row.Product {
			return Decoded{}, ErrBatch
		}
		key := "linxbig/movment/" + strconv.FormatInt(int64(filial), 10) + "/" + *row.Movement
		if seen[key] {
			return Decoded{}, ErrBatch
		}
		seen[key] = true
		mapped, e := mapper.MapValues(names, cells[:])
		if e != nil && !errors.Is(e, soldcore.ErrOutsideProfile) {
			return Decoded{}, ErrBatch
		}
		result.rows = append(result.rows, row)
		if e == nil {
			result.items = append(result.items, mapped.Item)
		}
	}
	if int64(len(result.rows)) != a.RowCount {
		return Decoded{}, ErrBatch
	}
	result.summary, e = salesbatch.Summarize(result.items)
	if e != nil {
		return Decoded{}, ErrBatch
	}
	result.valid = true
	return result, nil
}
