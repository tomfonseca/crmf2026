package deltasync

import "testing"

// The first admission may finish one empty page after preflight used the entire
// budget. It must persist that hour and eventually reach sales, not restart 00h.
func TestExpiredBudgetMakesDurableProgressThroughEmptyHours(t *testing.T) {
	r, src, facts := runnerFixture(t)
	src.rows = append(src.rows, fixtureRow(1, src.day))
	expireEveryCycle(r, src)
	for cycle := 0; cycle < 35; cycle++ {
		src.starts = nil
		runTenSeconds(t, r)
		if len(src.starts) > 1 {
			t.Fatal("budget ignored with no sent batch", len(src.starts))
		}
	}
	if len(facts) != 1 {
		t.Fatal("empty-hour admission starved sales")
	}
	st, e := r.Local.SyncState(t.Context())
	if e != nil || !st.DeltaInitialized || st.StartDay != src.day {
		t.Fatal("bootstrap not durably pinned", e)
	}
	for _, h := range st.Hours[src.day] {
		if !h.Known {
			t.Fatal("empty hours did not converge")
		}
	}
}
