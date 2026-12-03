package deltasync

import (
	"crypto/sha512"
	"fmt"
	"testing"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

func fixtureRow(id int, day string) rawsales.Row {
	s := func(v string) *string { return &v }
	return rawsales.FromCells([12]*string{s("4"), s(fmt.Sprint(id)), s("1"), s(day + " 10:00:00"), s("1"), s("10.00"), s("10.00"), s("2"), s("S"), s("N"), s("N"), s("7")})
}
func TestPlanDensePagesDaysAndWatermarks(t *testing.T) {
	var rows []rawsales.Row
	for i := 1; i <= 2001; i++ {
		rows = append(rows, fixtureRow(i, "2026-04-01"))
	}
	rows = append(rows, fixtureRow(2002, "2026-04-02"), fixtureRow(1, "2026-04-01"))
	batches, e := Plan(rows)
	if e != nil || len(batches) != 4 {
		t.Fatal(len(batches), e)
	}
	count := 0
	for _, b := range batches {
		count += len(b.Rows)
		size, e := EncodedSize(b.Rows)
		if e != nil || size > MaxInlineBytes || len(b.Rows) > 1000 || b.From >= b.To {
			t.Fatal("invalid bounded batch", e)
		}
	}
	if count != 2002 || batches[0].From != 0 || batches[0].To != 1000 || batches[3].Day != "2026-04-02" {
		t.Fatal("dedup/day/watermarks")
	}
}
func TestPlanSplitsPhysicalByteCeiling(t *testing.T) {
	var rows []rawsales.Row
	for i := 1; i <= 1000; i++ {
		cells := fixtureRow(i, "2026-04-01").Cells()
		for col := range cells {
			if col == 0 || col == 1 || col == 3 {
				continue
			}
			hash := sha512.Sum512([]byte(fmt.Sprintf("synthetic/%d/%d", i, col)))
			value := fmt.Sprintf("%x", hash)
			cells[col] = &value
		}
		rows = append(rows, rawsales.FromCells(cells))
	}
	batches, e := Plan(rows)
	if e != nil || len(batches) <= 1 {
		t.Fatal("physical byte limit not exercised", e)
	}
	count := 0
	for _, batch := range batches {
		size, e := EncodedSize(batch.Rows)
		if e != nil || size > MaxInlineBytes {
			t.Fatal("oversized batch", e)
		}
		count += len(batch.Rows)
	}
	if count != 1000 {
		t.Fatal("rows lost while splitting")
	}
}

func TestChangedHourCancelDeleteAndFirstExecution(t *testing.T) {
	row := fixtureRow(1, "2026-04-01")
	sum := rawsales.Sum([]rawsales.Row{row})
	day := source.DaySum{Day: "2026-04-01", Hours: []source.HourSum{{Hour: 10, Sum: sum}}}
	st := spool.SyncState{Hours: map[string][24]spool.ConfirmedHour{}}
	if len(ChangedHours(st, day)) != 24 {
		t.Fatal("first execution must inspect all hours")
	}
	var hours [24]spool.ConfirmedHour
	for h := range hours {
		hours[h].Known = true
	}
	hours[10].Sum = sum
	st.Hours[day.Day] = hours
	if len(ChangedHours(st, day)) != 0 {
		t.Fatal("unchanged hour resent")
	}
	cancelled := "S"
	row.Cancelled = &cancelled
	day.Hours[0].Sum = rawsales.Sum([]rawsales.Row{row})
	if got := ChangedHours(st, day); len(got) != 1 || got[0] != 10 {
		t.Fatal("cancellation missed")
	}
	day.Hours = nil
	if len(ChangedHours(st, day)) != 1 {
		t.Fatal("physical deletion missed")
	}
	hours[10].Sum = rawsales.Checksum{}
	st.Hours[day.Day] = hours
	if len(ChangedHours(st, day)) != 0 {
		t.Fatal("physical deletion loops")
	}
	if PreviousDay("2026-04-01") != "2026-03-31" || DefaultOverlap != 0 {
		t.Fatal("rollover/default")
	}
}
