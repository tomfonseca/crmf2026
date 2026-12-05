package deltasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestCycleTelemetrySequenceRotationAndRestart(t *testing.T) {
	r, src, _ := runnerFixture(t)
	r.Timezone = "America/Sao_Paulo"
	stamp := time.Date(2026, 4, 1, 14, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return stamp }
	src.rows = []rawsales.Row{fixtureRow(1, src.day)}
	if e := r.Run(t.Context(), true, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	s, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || s == nil || s.Mode != "delta" || s.Cycles != "p" || s.DataThrough != stamp.Format(time.RFC3339) || s.ERPLastReadAt == "" || s.History != nil {
		t.Fatalf("first: %+v %v", s, e)
	}
	if e = r.Run(t.Context(), true, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	s, _ = r.Local.SyncTelemetry(t.Context())
	if s.Mode != "idle" || s.Cycles != "pa" {
		t.Fatalf("idle %+v", s)
	}
	// A late correction below the watermark is a repair, not an initial load.
	src.rows[0] = fixtureRow(1, src.day)
	value := "12.00"
	src.rows[0].Quantity = &value
	older := src.day + " 09:00:00"
	src.rows[0].LocalTime = &older
	if e = r.Run(t.Context(), true, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	s, _ = r.Local.SyncTelemetry(t.Context())
	if s.Mode != "repair" || s.Cycles != "par" || s.HourCheck == nil || s.DataThrough != stamp.Format(time.RFC3339) {
		t.Fatalf("repair %+v", s)
	}
	expected := s.Cycles
	for i := 0; i < 45; i++ {
		stamp = stamp.Add(30 * time.Second)
		if e = r.Run(t.Context(), true, 30*time.Second); e != nil {
			t.Fatal(e)
		}
		expected += "a"
		if len(expected) > 40 {
			expected = expected[1:]
		}
	}
	s, _ = r.Local.SyncTelemetry(t.Context())
	if s.Cycles != expected || len(s.Cycles) != 40 || s.LastCycleMS == nil || s.NextCycleAt == "" {
		t.Fatalf("rotation %+v", s)
	}
	if e = r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := spool.Open(t.Context(), src.root, 4)
	if e != nil {
		t.Fatal(e)
	}
	r.Local = reopened
	defer reopened.Close()
	restored, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || restored.Cycles != s.Cycles || restored.DataThrough != s.DataThrough || restored.LastCycleAt != s.LastCycleAt {
		t.Fatalf("restart %+v %v", restored, e)
	}
}
func TestUnacceptedBatchNeverAdvancesDataThrough(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(map[bool]string{false: "network", true: "cancelled"}[cancel], func(t *testing.T) {
			r, src, _ := runnerFixture(t)
			r.Timezone = "America/Sao_Paulo"
			src.rows = []rawsales.Row{fixtureRow(1, src.day)}
			send := r.Send
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			r.Send = func(context.Context, string) (spool.InlineRecord, error) {
				if cancel {
					stop()
				}
				return spool.InlineRecord{}, errors.New("synthetic transport failure")
			}
			if e := r.Run(ctx, true, time.Minute); e == nil {
				t.Fatal("failure hidden")
			}
			s, e := r.Local.SyncTelemetry(t.Context())
			if e != nil || s == nil || s.DataThrough != "" || s.Mode != "blocked" || s.Cycles != "f" {
				t.Fatalf("unconfirmed %+v %v", s, e)
			}
			if len(s.Failures) != 1 || s.Failures[0].Stage != "ciclo" || len(s.CycleLog) != 1 || s.CycleLog[0].Result != "f" {
				t.Fatalf("missing failure detail %+v", s)
			}
			r.Send = send
			if e = r.Run(t.Context(), true, time.Minute); e != nil {
				t.Fatal(e)
			}
			s, _ = r.Local.SyncTelemetry(t.Context())
			if s.DataThrough == "" || s.DataThrough > s.ERPLastReadAt || s.Cycles != "fr" {
				t.Fatalf("recovered %+v", s)
			}
		})
	}
}
func TestTelemetryUnknownsAndUnauthorized(t *testing.T) {
	r, src, _ := runnerFixture(t)
	if e := r.Run(t.Context(), false, time.Minute); e != nil || src.calls != 0 {
		t.Fatal("unauthorized source read", e)
	}
	if e := r.Run(t.Context(), true, time.Minute); e != nil {
		t.Fatal(e)
	}
	s, e := r.Local.SyncTelemetry(t.Context())
	if e != nil || s.DataThrough == "" || s.History != nil || s.Mode == "initial" {
		t.Fatalf("invented %+v %v", s, e)
	}
}
