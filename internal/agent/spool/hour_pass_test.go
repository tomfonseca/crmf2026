package spool

import (
	"testing"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
)

func TestHourPassCursorMovesOnlyWithProcessedReceiptAndSurvivesReopen(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	if e := s.EnableSync(ctx, target); e != nil {
		t.Fatal(e)
	}
	pass := HourPass{Day: "2026-04-01", Hour: 10, Reference: rawsales.Checksum{Count: 2, Sum: 17, Xor: 3}}
	if _, e := s.BeginSyncHour(ctx, pass); e != nil {
		t.Fatal(e)
	}
	replacement := pass
	replacement.Reference.Sum++
	existing, e := s.BeginSyncHour(ctx, replacement)
	if e != nil || existing != pass {
		t.Fatal("initial pass reference replaced", e)
	}
	r := syncInline(t, s, receipt, target)
	next := pass
	next.Time = pass.Day + " 10:00:00"
	next.ID = 1
	if e = s.StageSync(ctx, r.LocalID, SyncPatch{Pass: &next}); e != nil {
		t.Fatal(e)
	}
	if s.ConfirmSync(ctx, r.LocalID) == nil {
		t.Fatal("pending confirmed cursor")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := Open(ctx, root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	st, e := reopened.SyncState(ctx)
	if e != nil || st.Pass == nil || *st.Pass != pass {
		t.Fatal("pending advanced cursor or lost reference", e)
	}
	r, e = reopened.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
	if e != nil {
		t.Fatal(e)
	}
	p := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: target.Identity, BatchID: uuid.New(), RequestID: r.RequestID, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: r.Announcement}}
	if _, e = reopened.UpdateInline(ctx, r, "processed", p); e != nil {
		t.Fatal(e)
	}
	if e = reopened.ConfirmSync(ctx, r.LocalID); e != nil {
		t.Fatal(e)
	}
	st, e = reopened.SyncState(ctx)
	if e != nil || st.Pass == nil || *st.Pass != next || st.Hours[pass.Day][10].Known {
		t.Fatal("receipt lost cursor or prematurely confirmed hour", e)
	}
	// The suffix disappeared before the next page. EOF may finish the pass
	// using its last receipt, but must keep its ORIGINAL (now stale) reference.
	if e = reopened.FinishEmptySyncHour(ctx, next); e != nil {
		t.Fatal(e)
	}
	st, e = reopened.SyncState(ctx)
	if e != nil || st.Pass != nil || st.Hours[pass.Day][10].Sum != pass.Reference {
		t.Fatal("EOF discarded original reference", e)
	}
}
func TestHourPassRejectsMalformedCursor(t *testing.T) {
	base := HourPass{Day: "2026-04-01", Hour: 10}
	for _, change := range []func(*HourPass){
		func(p *HourPass) { p.ID = 1 }, func(p *HourPass) { p.Time = "2026-04-01 10:00:00" },
		func(p *HourPass) { p.Time = "2026-04-01 11:00:00"; p.ID = 1 }, func(p *HourPass) { p.Day = "invalid" },
		func(p *HourPass) { p.Reference.Count = -1 }, func(p *HourPass) { p.Reference.Sum = 1 },
	} {
		p := base
		change(&p)
		if p.Valid() {
			t.Fatal("malformed pass accepted")
		}
	}
}
