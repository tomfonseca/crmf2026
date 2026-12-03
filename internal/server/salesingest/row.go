package salesingest

import (
	"errors"
	"strconv"
	"unicode/utf8"

	candidate "github.com/crmf/crmf/connectors/linxbig/sold-subset/v1"
	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
	"github.com/crmf/crmf/internal/salesbatch"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/crmf/crmf/internal/storetime"
)

type rowMapper struct {
	mapper *soldmap.Mapper
	clock  *storetime.Parser
	names  []string
	filial int32
}

type mappedRow struct {
	movement int64
	key, day string
	item     salesbatch.Item
	sold     bool
}

func newRowMapper(filial int32) (*rowMapper, error) {
	metadata, err := candidate.Metadata()
	if err != nil {
		return nil, ErrBatch
	}
	mapper, err := soldmap.New(filial, "America/Sao_Paulo", metadata)
	if err != nil {
		return nil, ErrBatch
	}
	clock, err := storetime.New("America/Sao_Paulo")
	if err != nil {
		return nil, ErrBatch
	}
	names := make([]string, len(metadata.Columns))
	for i, c := range metadata.Columns {
		names[i] = c.Name
	}
	return &rowMapper{mapper, clock, names, filial}, nil
}

// mapRow is the shared Decode/ApplyRows projection. Unsupported source states
// remain raw rows; they are not declarations of coverage or deletion authority.
func (m *rowMapper) mapRow(row rawsales.Row) (mappedRow, error) {
	cells := row.Cells()
	for _, v := range cells {
		if v != nil && (len(*v) > 128 || !utf8.ValidString(*v)) {
			return mappedRow{}, ErrBatch
		}
	}
	if row.LocalTime == nil || row.Movement == nil || row.Product == nil {
		return mappedRow{}, ErrBatch
	}
	when, err := m.clock.Resolve(*row.LocalTime)
	if err != nil {
		return mappedRow{}, ErrBatch
	}
	movement, err := strconv.ParseInt(*row.Movement, 10, 64)
	if err != nil || strconv.FormatInt(movement, 10) != *row.Movement {
		return mappedRow{}, ErrBatch
	}
	product, err := strconv.ParseInt(*row.Product, 10, 32)
	if err != nil || strconv.FormatInt(product, 10) != *row.Product {
		return mappedRow{}, ErrBatch
	}
	mapped, err := m.mapper.MapValues(m.names, cells[:])
	if err != nil && !errors.Is(err, soldcore.ErrOutsideProfile) {
		return mappedRow{}, ErrBatch
	}
	return mappedRow{movement: movement, key: "linxbig/movment/" + strconv.FormatInt(int64(m.filial), 10) + "/" + *row.Movement, day: when.BusinessDate, item: mapped.Item, sold: err == nil}, nil
}
