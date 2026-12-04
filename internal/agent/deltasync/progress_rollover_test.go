package deltasync

import (
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"testing"
)

func TestPassRechecksChangedPrefixEvenAfterMultipleDayRollover(t *testing.T) {
	r, src, facts := runnerFixture(t)
	oldDay := src.day
	for i := 1; i <= 3001; i++ {
		row := fixtureRow(i, oldDay)
		stamp := oldDay + " 00:00:00"
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	initial := rawsales.Sum(src.rows)
	expireEveryCycle(r, src)
	runTenSeconds(t, r)
	cancelled := "S"
	src.rows[0].Cancelled = &cancelled
	src.day = "2026-04-03"
	for cycle := 2; cycle <= 4; cycle++ {
		runTenSeconds(t, r)
	}
	st, _ := r.Local.SyncState(t.Context())
	if st.Pass != nil || st.Hours[oldDay][0].Sum != initial || !st.Verify[oldDay][0] || *facts["1"].Cancelled != "N" {
		t.Fatal("original pass was not retained for later verification")
	}
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	r.Local = reopened
	// The finished pass belongs to D-2, not today's normal D0/D-1 checks. It
	// must still receive the fresh comparison promised for every completed pass.
	runTenSeconds(t, r)
	if *facts["1"].Cancelled != "S" {
		t.Fatal("day rollover hid a changed sent prefix")
	}
	for cycle := 2; cycle <= 4; cycle++ {
		runTenSeconds(t, r)
	}
	st, _ = r.Local.SyncState(t.Context())
	if st.Pass != nil || st.Hours[oldDay][0].Sum != rawsales.Sum(src.rows) {
		t.Fatal("rollover repair did not finish")
	}
	r.Now = nil
	r.Source = src
	run(t, r)
	st, _ = r.Local.SyncState(t.Context())
	if st.Verify[oldDay][0] {
		t.Fatal("stable verification never retired")
	}
}
