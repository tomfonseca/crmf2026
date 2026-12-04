package deltasync

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

// Advancing only the budget clock makes a 10s interval reproducibly expire
// during preflight, without making the suite sleep 6s for each cycle.
type expiredBudgetSource struct {
	*memorySource
	advance func()
}

func (s expiredBudgetSource) Clock(ctx context.Context) (string, error) {
	s.advance()
	return s.memorySource.Clock(ctx)
}
func expireEveryCycle(r *Runner, src *memorySource) {
	now := time.Now()
	r.Now = func() time.Time { return now }
	r.Source = expiredBudgetSource{src, func() { now = now.Add(6 * time.Second) }}
}
func runTenSeconds(t *testing.T, r *Runner) {
	t.Helper()
	if e := r.Run(t.Context(), true, 10*time.Second); e != nil {
		t.Fatal(e)
	}
}
func TestDurableHourProgressAcrossSevenExpiredBudgetCycles(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 6001; i++ {
		row := fixtureRow(i, src.day)
		stamp := src.day + " 00:00:00"
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	initial := rawsales.Sum(src.rows)
	expireEveryCycle(r, src)
	for cycle := 1; cycle <= 7; cycle++ {
		src.starts = nil
		runTenSeconds(t, r)
		records, e := r.Local.InlineTransfers(t.Context())
		if e != nil || len(records) != cycle {
			t.Fatal("not exactly one batch per expired-budget cycle", cycle, e)
		}
		st, e := r.Local.SyncState(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		if cycle < 7 {
			if st.Pass == nil || st.Pass.ID != int64(cycle*1000) || st.Pass.Reference != initial || st.Hours[src.day][0].Known {
				t.Fatal("cursor/reference advanced incorrectly", cycle)
			}
		} else if st.Pass != nil || !st.Hours[src.day][0].Known || st.Hours[src.day][0].Sum != initial {
			t.Fatal("hour did not finish")
		}
		if cycle > 1 && (len(src.starts) == 0 || src.starts[0].ID != int64((cycle-1)*1000)) {
			t.Fatal("hour restarted from zero", cycle)
		}
		if cycle == 3 {
			if e = r.Local.Close(); e != nil {
				t.Fatal(e)
			}
			reopened, e := spool.Open(t.Context(), src.root, 4)
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = reopened.Close() })
			r.Local = reopened
			persisted, e := reopened.SyncState(t.Context())
			if e != nil || persisted.Pass == nil || persisted.Pass.ID != 3000 || persisted.Pass.Reference != initial {
				t.Fatal("restart lost progress", e)
			}
		}
	}
	if len(facts) != 6001 {
		t.Fatal("hour lost rows")
	}
}
func TestChangedSentPrefixIsRepairedInNextDurablePass(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for i := 1; i <= 5001; i++ {
		row := fixtureRow(i, src.day)
		stamp := src.day + " 00:00:00"
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	initial := rawsales.Sum(src.rows)
	expireEveryCycle(r, src)
	runTenSeconds(t, r)
	cancelled := "S"
	src.rows[0].Cancelled = &cancelled
	changed := rawsales.Sum(src.rows)
	for cycle := 2; cycle <= 6; cycle++ {
		runTenSeconds(t, r)
		if cycle < 6 {
			st, _ := r.Local.SyncState(t.Context())
			if st.Pass == nil || st.Pass.Reference != initial {
				t.Fatal("active pass reference was replaced")
			}
		}
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Pass != nil || st.Hours[src.day][0].Sum != initial || *facts["1"].Cancelled != "N" {
		t.Fatal("did not finish original pass before repairing prefix")
	}
	src.starts = nil
	runTenSeconds(t, r)
	if len(src.starts) == 0 || src.starts[0].ID != 0 || *facts["1"].Cancelled != "S" {
		t.Fatal("next pass did not resend changed prefix")
	}
	for cycle := 2; cycle <= 6; cycle++ {
		runTenSeconds(t, r)
	}
	st, _ = r.Local.SyncState(t.Context())
	if st.Pass != nil || st.Hours[src.day][0].Sum != changed || len(facts) != 5001 {
		t.Fatal("repair pass did not converge")
	}
}
func TestTenSecondBootstrapWholeDayCompletesInFiniteCycles(t *testing.T) {
	r, src, facts := runnerFixture(t)
	for hour := 0; hour < 24; hour++ {
		for i := 1; i <= 3; i++ {
			row := fixtureRow(hour*3+i, src.day)
			stamp := fmt.Sprintf("%s %02d:00:00", src.day, hour)
			row.LocalTime = &stamp
			src.rows = append(src.rows, row)
		}
	}
	expireEveryCycle(r, src)
	for cycle := 1; cycle <= 24; cycle++ {
		runTenSeconds(t, r)
		if len(facts) != cycle*3 {
			t.Fatal("bootstrap made no minimum progress", cycle, len(facts))
		}
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Pass != nil {
		t.Fatal("bootstrap left a partial hour")
	}
	for hour, h := range st.Hours[src.day] {
		if !h.Known {
			t.Fatal("unconfirmed bootstrap hour", hour)
		}
	}
	before, _ := r.Local.InlineTransfers(t.Context())
	runTenSeconds(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(before) != len(after) || len(facts) != 72 {
		t.Fatal("completed bootstrap restarted")
	}
}
