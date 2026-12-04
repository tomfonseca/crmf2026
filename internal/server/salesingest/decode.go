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

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/parquetenvelope"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"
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
	limit := rawsales.MaxRows
	if a.Version == 3 {
		limit = 5000
	}
	if ctx.Err() != nil || int64(len(data)) != a.Size || a.Size > rawsales.MaxFileBytes || a.RowCount > int64(limit) {
		return out, ErrBatch
	}
	encoded, e := json.Marshal(a)
	if e != nil {
		return out, ErrBatch
	}
	if _, e = batchmeta.Decode(bytes.NewReader(encoded)); e != nil || (a.Version == 1 && a.WindowFrom != a.WindowTo) || (a.Version == 2 && a.Mode != "delta") || (a.Version == 3 && (a.Track != "cold" || a.Mode != "snapshot")) {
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
	if a.Version == 3 {
		for _, group := range f.Metadata().RowGroups {
			for _, column := range group.Columns {
				if column.MetaData.Codec != format.Zstd {
					return out, ErrBatch
				}
			}
		}
	}
	mapper, e := newRowMapper(filial)
	if e != nil {
		return out, ErrBatch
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
		if len(result.rows) >= limit {
			return Decoded{}, ErrBatch
		}
		row := one[0]
		mapped, e := mapper.mapRow(row)
		if e != nil || mapped.day < a.WindowFrom || mapped.day > a.WindowTo || (a.Version == 2 && mapped.movement > a.WatermarkTo) {
			return Decoded{}, ErrBatch
		}
		if seen[mapped.key] {
			return Decoded{}, ErrBatch
		}
		seen[mapped.key] = true
		result.rows = append(result.rows, row)
		if mapped.sold {
			result.items = append(result.items, mapped.item)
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
