package deltasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestGroupedRepairReceiptAtomicFailureAndRestart(t *testing.T) {
	r, src, _ := runnerFixture(t)
	for i := 1; i <= 3; i++ {
		row := fixtureRow(i, src.day)
		stamp := src.day + []string{"", " 09:00:00", " 10:00:00", " 11:00:00"}[i]
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	run(t, r)
	before, _ := r.Local.InlineTransfers(t.Context())
	prior, _ := r.Local.SyncState(t.Context())
	for i := range src.rows {
		v := "S"
		src.rows[i].Cancelled = &v
	}
	send := r.Send
	r.Send = func(context.Context, string) (spool.InlineRecord, error) {
		return spool.InlineRecord{}, errors.New("synthetic send failure")
	}
	if r.Run(t.Context(), true, time.Minute) == nil {
		t.Fatal("failure swallowed")
	}
	state, _ := r.Local.SyncState(t.Context())
	for _, h := range []int{9, 10, 11} {
		if state.Hours[src.day][h] != prior.Hours[src.day][h] {
			t.Fatal("failed group advanced hour", h)
		}
	}
	root := src.root
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	local, e := spool.Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer local.Close()
	r.Local = local
	r.Send = send
	run(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(after) != len(before)+1 {
		t.Fatalf("want one grouped repair lot, got %d", len(after)-len(before))
	}
	state, _ = r.Local.SyncState(t.Context())
	for i, h := range []int{9, 10, 11} {
		if state.Hours[src.day][h].Sum != rawsales.Sum(src.rows[i:i+1]) {
			t.Fatal("hour not confirmed", h)
		}
	}
	count := len(after)
	run(t, r)
	after, _ = r.Local.InlineTransfers(t.Context())
	if len(after) != count {
		t.Fatal("accepted group replayed")
	}
}

func TestUpgrade040LegacyPassResumesAcceptedPrefix(t *testing.T) {
	r, src, _ := runnerFixture(t)
	for i := 1; i <= 2401; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	r.BatchLimit = 1
	run(t, r)
	legacy, e := r.Local.SyncState(t.Context())
	if e != nil || legacy.Pass == nil || legacy.Pass.ID != 1000 {
		t.Fatal("legacy fixture", e)
	}
	if e = r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	r.Local, e = spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Local.Close()
	src.starts = nil
	r.BatchLimit = 20
	run(t, r)
	if len(src.starts) == 0 || src.starts[0].ID != 1000 {
		t.Fatal("upgrade resent accepted prefix", src.starts)
	}
	state, _ := r.Local.SyncState(t.Context())
	if state.Pass != nil || state.Hours[src.day][10].Sum != legacy.Pass.Reference {
		t.Fatal("upgrade lost reference")
	}
}

func TestFreshDeltaWhileRepairContinues(t *testing.T) {
	r, src, _ := runnerFixture(t)
	at := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return at }
	run(t, r)
	for i := 1; i <= 6001; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	// Establish the delta watermark without claiming hourly coverage.
	if e := r.Local.SaveSyncCursor(t.Context(), src.day, 6001, false); e != nil {
		t.Fatal(e)
	}
	at = at.Add(time.Minute)
	wantThrough := at.Format(time.RFC3339)
	send := r.Send
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		at = at.Add(time.Second)
		return send(ctx, id)
	}
	r.BatchLimit = 1
	run(t, r)
	telemetry, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || telemetry.DataThrough != wantThrough || telemetry.Mode != "repair" || telemetry.Cycles != "ar" {
		t.Fatalf("repair froze fresh delta: %+v %v", telemetry, e)
	}
	state, _ := r.Local.SyncState(t.Context())
	if state.Pass == nil {
		t.Fatal("fixture did not leave repair pending")
	}
}

func TestDeltaBudgetExhaustionDoesNotAdvanceFreshness(t *testing.T) {
	r, src, _ := runnerFixture(t)
	at := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return at }
	run(t, r)
	baseline := at.Format(time.RFC3339)
	for i := 1; i <= 2401; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	at = at.Add(time.Minute)
	r.BatchLimit = 1
	run(t, r)
	telemetry, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || telemetry.DataThrough != baseline || telemetry.Cycles != "ar" {
		t.Fatalf("incomplete delta advanced freshness: %+v %v", telemetry, e)
	}
}

func TestGroupedRepairRespectsExistingHotRowCeiling(t *testing.T) {
	r, src, _ := runnerFixture(t)
	for i := 1; i <= 1200; i++ {
		row := fixtureRow(i, src.day)
		stamp := src.day + " 09:00:00"
		if i > 600 {
			stamp = src.day + " 10:00:00"
		}
		row.LocalTime = &stamp
		src.rows = append(src.rows, row)
	}
	run(t, r)
	before, _ := r.Local.InlineTransfers(t.Context())
	for i := range src.rows {
		v := "S"
		src.rows[i].Cancelled = &v
	}
	run(t, r)
	after, _ := r.Local.InlineTransfers(t.Context())
	if len(after)-len(before) != 2 {
		t.Fatalf("want 2 bounded repair lots, got %d", len(after)-len(before))
	}
	for _, record := range after {
		if record.Announcement.RowCount > rawsales.MaxRows || record.Announcement.Size > MaxInlineBytes {
			t.Fatal("oversized repair")
		}
	}
	state, _ := r.Local.SyncState(t.Context())
	for i, h := range []int{9, 10} {
		if state.Hours[src.day][h].Sum != rawsales.Sum(src.rows[i*600:(i+1)*600]) {
			t.Fatal("split group lost checkpoint", h)
		}
	}
}
