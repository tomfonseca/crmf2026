package spool

import (
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"testing"
)

func TestGroupedCheckpointsProcessedBeforeCrashApplyTogether(t *testing.T) {
	s, root, receipt := transferLot(t)
	ctx := t.Context()
	target := transferTarget()
	if err := s.EnableSync(ctx, target); err != nil {
		t.Fatal(err)
	}
	r := syncInline(t, s, receipt, target)
	patch := SyncPatch{Day: "2026-04-01", Hours: []HourCheckpoint{{9, rawsales.Checksum{Count: 1, Sum: 17}}, {10, rawsales.Checksum{Count: 2, Sum: 19}}}}
	if err := s.StageSync(ctx, r.LocalID, patch); err != nil {
		t.Fatal(err)
	}
	if s.ConfirmSync(ctx, r.LocalID) == nil {
		t.Fatal("pending group confirmed")
	}
	state, _ := s.SyncState(ctx)
	if state.Hours[patch.Day][9].Known || state.Hours[patch.Day][10].Known {
		t.Fatal("pending changed hours")
	}
	r, err := s.UpdateInline(ctx, r, "pending", rawprotocol.Processing{})
	if err != nil {
		t.Fatal(err)
	}
	p := rawprotocol.Processing{Processed: true, Receipt: rawprotocol.Status{Identity: target.Identity, BatchID: uuid.New(), RequestID: r.RequestID, State: "raw_received", RawVerified: true, RawOnly: true, Announcement: r.Announcement}}
	if _, err = s.UpdateInline(ctx, r, "processed", p); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, root, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for i := 0; i < 2; i++ {
		if err = reopened.ConfirmSync(ctx, r.LocalID); err != nil {
			t.Fatal(err)
		}
	}
	state, err = reopened.SyncState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range patch.Hours {
		if !state.Hours[patch.Day][h.Hour].Known || state.Hours[patch.Day][h.Hour].Sum != h.Sum || !state.Verify[patch.Day][h.Hour] {
			t.Fatal("group not applied", h.Hour)
		}
	}
}

func TestGroupedCheckpointsRejectMixedDuplicateAndInvalidHours(t *testing.T) {
	sum := rawsales.Checksum{Count: 1}
	hour := 9
	for _, p := range []SyncPatch{
		{Day: "2026-04-01", Hours: []HourCheckpoint{{9, sum}, {9, sum}}},
		{Day: "2026-04-01", Hours: []HourCheckpoint{{24, sum}}},
		{Day: "2026-04-01", Hours: []HourCheckpoint{{9, sum}}, Hour: &hour},
		{Day: "invalid", Hours: []HourCheckpoint{{9, sum}}},
		{Day: "2026-04-01", Hours: []HourCheckpoint{{9, rawsales.Checksum{}}}},
	} {
		if p.validHours() {
			t.Fatal("invalid group accepted")
		}
	}
}
