package deltasync

import (
	"github.com/crmf/crmf/internal/agent/spool"
	"testing"
)

// Regression of .tools/e16a_boundary_probe_test.go: processed lots alone do
// not close a day. Cold must wait for both its pass and later verification.
func TestColdWaitsForResumableHotPassAndVerification(t *testing.T) {
	r, src, facts := runnerFixture(t)
	x := src.day
	for i := 1; i <= 3001; i++ {
		row := fixtureRow(i, x)
		stamp := x + " 00:00:00"
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	expireEveryCycle(r, src)
	runTenSeconds(t, r)
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	r.Local = reopened
	src.day = "2026-04-03"
	records, e := r.Local.InlineTransfers(t.Context())
	if e != nil || len(records) != 1 {
		t.Fatal(e)
	}
	for _, record := range records {
		if record.InlineState != "processed" {
			t.Fatal("fixture has pending lots")
		}
	}
	for len(facts) < 3001 {
		ready, e := r.Local.HandOffCold(t.Context(), x, src.day)
		if e != nil || ready {
			t.Fatal("cold overtook unfinished pass", e)
		}
		runTenSeconds(t, r)
	}
	st, e := r.Local.SyncState(t.Context())
	if e != nil || st.Pass != nil || !st.Verify[x][0] {
		t.Fatal("missing final verification", e)
	}
	if ready, e := r.Local.HandOffCold(t.Context(), x, src.day); e != nil || ready {
		t.Fatal("cold overtook verification", e)
	}
	r.Now = nil
	r.Source = src
	run(t, r)
	if ready, e := r.Local.HandOffCold(t.Context(), x, src.day); e != nil || !ready {
		t.Fatal("cold did not acquire stable day", e)
	}
	before, _ := r.Local.InlineTransfers(t.Context())
	run(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(before) != len(after) {
		t.Fatal("hot wrote handed-off day")
	}
	if _, e = r.Local.BeginSyncHour(t.Context(), spool.HourPass{Day: x, Hour: 1}); e == nil {
		t.Fatal("hot reopened a handed-off day")
	}
	if e = r.Local.AcknowledgeSyncHour(t.Context(), x, 0, st.Hours[x][0].Sum); e == nil {
		t.Fatal("hot verified a handed-off day")
	}
	if e = r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	again, e := spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer again.Close()
	st, e = again.SyncState(t.Context())
	if e != nil || !st.ColdDays[x] {
		t.Fatal("restart lost handoff", e)
	}
}

func TestColdRejectsHotDays(t *testing.T) {
	r, src, _ := runnerFixture(t)
	run(t, r)
	for _, day := range []string{src.day, PreviousDay(src.day)} {
		if ready, e := r.Local.HandOffCold(t.Context(), day, src.day); e == nil || ready {
			t.Fatal("hot day admitted")
		}
	}
}
