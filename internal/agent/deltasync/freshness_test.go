package deltasync

import (
	"context"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestDataThroughAdvancesOnQuietCompletedCycle(t *testing.T) {
	r, _, _ := runnerFixture(t)
	at := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return at }
	for i := 0; i < 2; i++ {
		at = at.Add(time.Minute)
		if e := r.Run(t.Context(), true, time.Minute); e != nil {
			t.Fatal(e)
		}
		s, e := r.Local.SyncTelemetry(t.Context())
		if e != nil || s.DataThrough != at.Format(time.RFC3339) || s.DataThrough != s.ERPLastReadAt || s.Cycles[i] != 'a' {
			t.Fatalf("quiet cycle must stay fresh: %+v %v", s, e)
		}
	}
}
func TestDataThroughDoesNotAdvanceOnPartiallyAcceptedCycle(t *testing.T) {
	r, src, _ := runnerFixture(t)
	r.Timezone = "America/Sao_Paulo"
	r.BatchLimit = 1
	for i := 1; i <= 1001; i++ {
		src.rows = append(src.rows, fixtureRow(i, src.day))
	}
	if e := r.Run(t.Context(), true, time.Minute); e != nil {
		t.Fatal(e)
	}
	s, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || s.DataThrough != "" || s.Cycles != "r" {
		t.Fatalf("partial cycle advanced freshness: %+v %v", s, e)
	}
}
func TestDataThroughUsesReadTimeNotSaleOrSendTime(t *testing.T) {
	r, src, _ := runnerFixture(t)
	r.Timezone = "America/Sao_Paulo"
	at := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	readAt := at
	r.Now = func() time.Time { return at }
	src.rows = []rawsales.Row{fixtureRow(1, src.day)}
	send := r.Send
	r.Send = func(ctx context.Context, id string) (spool.InlineRecord, error) {
		at = at.Add(time.Second)
		return send(ctx, id)
	}
	if e := r.Run(t.Context(), true, time.Minute); e != nil {
		t.Fatal(e)
	}
	s, e := r.Local.SyncTelemetry(t.Context())
	// Hour reads after the send can finish later than the initial read; the last
	// actual read, not the sale at 10:00, is the freshness checkpoint.
	if e != nil || s.DataThrough == "2026-04-01T13:00:00Z" || s.DataThrough == "" || s.DataThrough != s.ERPLastReadAt || s.DataThrough < readAt.Format(time.RFC3339) {
		t.Fatalf("wrong freshness origin: %+v %v", s, e)
	}
}
