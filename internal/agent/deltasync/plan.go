// Package deltasync plans and coordinates bounded serial delta synchronization.
package deltasync

import (
	"bytes"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

// DefaultOverlap is configurable through Runner.Overlap. Hour checksums, not ID
// overlap, guarantee discovery of late arrivals and corrections below watermark.
const DefaultOverlap int64 = 0
const MaxBatches = 20
const MaxInlineBytes = 256 << 10

var ErrPlan = errors.New("delta synchronization plan invalid")

type Batch struct {
	Day      string
	Rows     []rawsales.Row
	From, To int64
}

func ChangedHours(state spool.SyncState, day source.DaySum) []int {
	var sums [24]rawsales.Checksum
	for _, h := range day.Hours {
		if h.Hour >= 0 && h.Hour < 24 {
			sums[h.Hour] = h.Sum
		}
	}
	confirmed := state.Hours[day.Day]
	var changed []int
	for h, sum := range sums {
		if !confirmed[h].Known || confirmed[h].Sum != sum {
			changed = append(changed, h)
		}
	}
	return changed
}
func PreviousDay(day string) string {
	d, e := time.Parse(time.DateOnly, day)
	if e != nil {
		return ""
	}
	return d.AddDate(0, 0, -1).Format(time.DateOnly)
}

// Plan unions rows by movement ID (later observations win), separates civil
// days, calculates metadata watermarks and enforces both physical batch limits.
// Inputs are bounded pages, never an entire source day held in memory.
func Plan(rows []rawsales.Row) ([]Batch, error) { return plan(rows, false) }

// plan's chronological mode preserves contiguous hour prefixes even when a
// page is split by the byte ceiling and IDs do not follow source timestamps.
func plan(rows []rawsales.Row, chronological bool) ([]Batch, error) {
	unique := map[int64]rawsales.Row{}
	for _, r := range rows {
		if r.Movement == nil || r.LocalTime == nil {
			return nil, ErrPlan
		}
		id, e := strconv.ParseInt(*r.Movement, 10, 64)
		if e != nil || id <= 0 || strconv.FormatInt(id, 10) != *r.Movement {
			return nil, ErrPlan
		}
		stamp, e := time.Parse("2006-01-02 15:04:05", *r.LocalTime)
		if e != nil || stamp.Format("2006-01-02 15:04:05") != *r.LocalTime {
			return nil, ErrPlan
		}
		unique[id] = r
	}
	ids := make([]int64, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := unique[ids[i]], unique[ids[j]]
		if chronological && *a.LocalTime != *b.LocalTime {
			return *a.LocalTime < *b.LocalTime
		}
		if (*a.LocalTime)[:10] != (*b.LocalTime)[:10] {
			return (*a.LocalTime)[:10] < (*b.LocalTime)[:10]
		}
		return ids[i] < ids[j]
	})
	var result []Batch
	var appendBatch func([]rawsales.Row) error
	appendBatch = func(page []rawsales.Row) error {
		size, e := EncodedSize(page)
		if e != nil {
			return e
		}
		if size > MaxInlineBytes {
			if len(page) <= 1 {
				return ErrPlan
			}
			mid := len(page) / 2
			if e = appendBatch(page[:mid]); e != nil {
				return e
			}
			return appendBatch(page[mid:])
		}
		low, high := int64(1<<63-1), int64(0)
		for _, r := range page {
			id, _ := strconv.ParseInt(*r.Movement, 10, 64)
			low = min(low, id)
			high = max(high, id)
		}
		result = append(result, Batch{Day: (*page[0].LocalTime)[:10], Rows: page, From: low - 1, To: high})
		return nil
	}
	for len(ids) > 0 {
		day := (*unique[ids[0]].LocalTime)[:10]
		n := 0
		var page []rawsales.Row
		for n < len(ids) && n < rawsales.MaxRows && (*unique[ids[n]].LocalTime)[:10] == day {
			page = append(page, unique[ids[n]])
			n++
		}
		if e := appendBatch(page); e != nil {
			return nil, e
		}
		ids = ids[n:]
	}
	return result, nil
}

// EncodedSize mirrors spool's deterministic writer including per-page flushes.
func EncodedSize(rows []rawsales.Row) (int, error) {
	var b bytes.Buffer
	w := parquet.NewGenericWriter[rawsales.Row](&b, parquet.Compression(&zstd.Codec{}), parquet.MaxRowsPerRowGroup(200), parquet.KeyValueMetadata("crmf.local.format", rawsales.Format))
	for i := 0; i < len(rows); i += 200 {
		page := rows[i:min(i+200, len(rows))]
		if _, e := w.Write(page); e != nil {
			return 0, e
		}
		if e := w.Flush(); e != nil {
			return 0, e
		}
	}
	if e := w.Close(); e != nil {
		return 0, e
	}
	return b.Len(), nil
}
