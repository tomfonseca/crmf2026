package salesingest

import (
	"context"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"strconv"
	"testing"
)

func TestColdDecode5000RowsDoesNotChangeHotLimit(t *testing.T) {
	rows := make([]rawsales.Row, 5000)
	for i := range rows {
		rows[i] = sourceRow(strconv.Itoa(i + 1))
	}
	a, b := wire(t, rows)
	a.Version = 3
	a.Mode = "snapshot"
	id, _ := uuid.NewV7()
	a.Generation = id.String()
	a.Part = 1
	a.Parts = 1
	a.DayRows = 5000
	sum := rawsales.Sum(rows)
	a.DayChecksum = batchmeta.DayChecksum{Count: sum.Count, Sum: sum.Sum, Xor: sum.Xor}
	if d, e := Decode(context.Background(), 4, a, b); e != nil || len(d.rows) != 5000 {
		t.Fatal("cold row limit", e)
	}
	a.Version = 2
	a.Mode = "delta"
	a.WatermarkTo = 5000
	if _, e := Decode(context.Background(), 4, a, b); e == nil {
		t.Fatal("hot limit changed")
	}
}
