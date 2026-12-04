package deltasync

import "testing"

func TestInitialMonthIncludesHotYesterday(t *testing.T) {
	r, src, facts := runnerFixture(t)
	yesterday := src.day
	src.day = "2026-04-02"
	src.rows = append(src.rows, fixtureRow(1, yesterday))
	run(t, r)
	if ready, e := r.Local.InitialHotReady(t.Context(), src.day); e != nil || ready {
		t.Fatal("invented yesterday coverage", e)
	}
	for i := 0; i < 3; i++ {
		run(t, r)
	}
	if ready, e := r.Local.InitialHotReady(t.Context(), src.day); e != nil || !ready || len(facts) != 1 {
		t.Fatal("yesterday bootstrap did not finish", e, len(facts))
	}
}
func TestHandedOffDayCannotBecomeHotAgain(t *testing.T) {
	r, src, _ := runnerFixture(t)
	run(t, r)
	old := "2026-03-30"
	if ready, e := r.Local.HandOffCold(t.Context(), old, src.day); e != nil || !ready {
		t.Fatal(ready, e)
	}
	// A clock rollback trying to open a new hot check must enter inspection,
	// rather than silently overriding the durable ownership marker.
	src.day = old
	if e := r.Run(t.Context(), true, 10e9); e != ErrPlan {
		t.Fatal("handed-off day reopened", e)
	}
}
