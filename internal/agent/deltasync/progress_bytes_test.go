package deltasync

import (
	"crypto/sha512"
	"fmt"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestByteSplitHourCursorConfirmsContiguousTimePrefix(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for id := 1; id <= 1000; id++ {
		cells := fixtureRow(id, src.day).Cells()
		for col := range cells {
			if col == 0 || col == 1 || col == 3 {
				continue
			}
			hash := sha512.Sum512([]byte(fmt.Sprintf("synthetic/hour/%d/%d", id, col)))
			value := fmt.Sprintf("%x", hash)
			cells[col] = &value
		}
		// ID order is deliberately the reverse of the hour's time order.
		base, _ := time.Parse("2006-01-02 15:04:05", src.day+" 10:00:00")
		stamp := base.Add(time.Duration(1000-id) * time.Second).Format("2006-01-02 15:04:05")
		cells[3] = &stamp
		src.rows = append(src.rows, rawsales.FromCells(cells))
	}
	reference := rawsales.Sum(src.rows)
	r.BatchLimit = 1
	previous := ""
	for cycle := 1; cycle <= 10; cycle++ {
		before := len(facts)
		run(t, r)
		st, e := r.Local.SyncState(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		if len(facts) <= before {
			t.Fatal("byte-split pass did not advance")
		}
		if st.Pass == nil {
			if len(facts) != 1000 || st.Hours[src.day][10].Sum != reference {
				t.Fatal("cursor skipped unsent time prefix")
			}
			return
		}
		if st.Pass.Time <= previous {
			t.Fatal("time cursor did not progress")
		}
		previous = st.Pass.Time
		for _, row := range src.rows {
			if *row.LocalTime <= st.Pass.Time {
				if _, ok := facts[*row.Movement]; !ok {
					t.Fatal("cursor confirmed a noncontiguous prefix")
				}
			}
		}
	}
	t.Fatal("bounded byte-split hour never finished")
}
