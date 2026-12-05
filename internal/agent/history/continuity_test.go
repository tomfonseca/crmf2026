package history

import (
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/shared/deviceclient"
)

func TestAgentUpgradeRetriesFailedDayWithNewGeneration(t *testing.T) {
	r, p, _ := fixture(t)
	r.Version = "0.4.4"
	p.receipt = deviceclient.ColdReceipt{State: "rejected", Reason: "invalid"}
	_, _ = r.Step(t.Context(), "2026-04-05", "2026-04-01")
	before, _ := r.Local.HistoryDays(t.Context())
	h, _, e := Progress("2026-04-05", "2026-03-01", "UTC", before)
	if e != nil || h.Percent != 0 {
		t.Fatal("failed day became coverage", h, e)
	}
	r.Version = "0.4.5"
	p.receipt = deviceclient.ColdReceipt{State: "applied"}
	done, e := r.Step(t.Context(), "2026-04-05", "2026-04-01")
	after, _ := r.Local.HistoryDays(t.Context())
	if e != nil || !done || len(after) != 1 || after[0].State != "confirmed" || after[0].Generation == before[0].Generation || p.reads != 2 {
		t.Fatalf("upgrade did not retry: %+v %v", after, e)
	}
}

func TestTransientFailureDefersOnlyOneDay(t *testing.T) {
	r, p, _ := fixture(t)
	p.fail = true
	if _, e := r.Step(t.Context(), "2026-04-05", "2026-04-01"); e == nil {
		t.Fatal("expected failure")
	}
	before, _ := r.Local.HistoryDays(t.Context())
	if before[0].NextAttempt == 0 {
		t.Fatal("retry deadline not persisted")
	}
	if done, e := r.Step(t.Context(), "2026-04-05", "2026-04-01"); e != nil || !done {
		t.Fatal(done, e)
	}
	days, _ := r.Local.HistoryDays(t.Context())
	if len(days) != 2 || days[0].Day != "2026-04-03" || days[0].Generation != before[0].Generation || days[0].State != "pending" || days[1].Day != "2026-04-02" || days[1].State != "confirmed" {
		t.Fatalf("transient blocked queue %+v", days)
	}
}

func TestPermanentRefusalDoesNotBlockPreviousDay(t *testing.T) {
	r, p, _ := fixture(t)
	p.receipt = deviceclient.ColdReceipt{State: "rejected", Reason: "invalid"}
	if _, e := r.Step(t.Context(), "2026-04-05", "2026-04-01"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	p.receipt = deviceclient.ColdReceipt{State: "applied"}
	if done, e := r.Step(t.Context(), "2026-04-05", "2026-04-01"); e != nil || !done {
		t.Fatal(done, e)
	}
	days, e := r.Local.HistoryDays(t.Context())
	if e != nil || len(days) != 2 || days[0].Day != "2026-04-03" || days[0].State != "failed" || days[1].Day != "2026-04-02" || days[1].State != "confirmed" {
		t.Fatalf("history stuck after refusal: %+v %v", days, e)
	}
}
