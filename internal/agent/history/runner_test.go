package history

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
	"github.com/parquet-go/parquet-go"
)

type peer struct {
	t            *testing.T
	calls, reads int
	fail         bool
	receipt      deviceclient.ColdReceipt
	keys         map[uuid.UUID]bool
}

func (p *peer) ColdPart(_ context.Context, _ string, key uuid.UUID, a batchmeta.Announcement, b []byte) error {
	p.calls++
	if len(b) > 256<<10 || a.RowCount > 5000 || a.Version != 3 || a.Track != "cold" || a.Mode != "snapshot" {
		p.t.Fatal("invalid part", a)
	}
	rows, e := parquet.Read[rawsales.Row](bytes.NewReader(b), int64(len(b)))
	if e != nil || len(rows) != int(a.RowCount) {
		p.t.Fatal("invalid parquet", e)
	}
	p.keys[key] = true
	if p.fail {
		p.fail = false
		return errors.New("synthetic lost response")
	}
	return nil
}
func (p *peer) ColdStatus(context.Context, string, string, string) (deviceclient.ColdReceipt, error) {
	return p.receipt, nil
}
func fixture(t *testing.T) (*Runner, *peer, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "cold")
	local, e := spool.Create(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = local.Close() })
	p := &peer{t: t, receipt: deviceclient.ColdReceipt{State: "applied"}, keys: map[uuid.UUID]bool{}}
	target := spool.TransferTarget{Origin: "https://synthetic.invalid", Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}}
	r := &Runner{Local: local, Target: target, Sender: p, Token: "synthetic"}
	r.Capture = func(context.Context, string, func([]rawsales.Row) error) (bool, error) { p.reads++; return true, nil }
	return r, p, root
}
func TestOrderPlanExpansionAndReduction(t *testing.T) {
	today, from := "2026-04-05", "2026-02-01"
	var days []spool.HistoryDay
	for _, want := range []string{"2026-04-03", "2026-04-02", "2026-04-01", "2026-03-31"} {
		got, e := Next(today, from, days)
		if e != nil || got != want {
			t.Fatal(got, want, e)
		}
		days = append(days, spool.HistoryDay{Day: got, State: "confirmed"})
	}
	got, _ := Next(today, "2026-04-01", days)
	if got != "" {
		t.Fatal("shrink forgot coverage", got)
	}
	got, _ = Next(today, "2026-01-01", days)
	if got != "2026-03-30" {
		t.Fatal("extension order", got)
	}
	days = append(days, spool.HistoryDay{Day: "2026-02-28", State: "sent"})
	got, _ = Next(today, "2026-04-01", days)
	if got != "" {
		t.Fatal("out-of-plan generation was not paused")
	}
}
func TestLostResponseRestartReusesGenerationAndPartKey(t *testing.T) {
	r, p, root := fixture(t)
	p.fail = true
	if _, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e == nil {
		t.Fatal("lost response hidden")
	}
	days, _ := r.Local.HistoryDays(t.Context())
	if len(days) != 1 || days[0].State != "pending" {
		t.Fatal(days)
	}
	generation := days[0].Generation
	if e := r.Local.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := spool.Open(t.Context(), root, 4)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	r.Local = reopened
	if e := r.Local.ClearHistoryRetry(t.Context(), "2026-04-01"); e != nil {
		t.Fatal(e)
	} // simulate an elapsed retry deadline
	if done, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e != nil || !done {
		t.Fatal(done, e)
	}
	days, _ = r.Local.HistoryDays(t.Context())
	if days[0].Generation != generation || days[0].State != "confirmed" || p.reads != 1 || len(p.keys) != 1 || p.calls != 2 {
		t.Fatal("not durable", days, p)
	}
	if done, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e != nil || done || p.calls != 2 {
		t.Fatal("confirmed day resent")
	}
}
func TestPendingRejectedAndSuperseded(t *testing.T) {
	for _, reason := range []string{"day_still_hot", "checksum_mismatch", "superseded", "invalid"} {
		t.Run(reason, func(t *testing.T) {
			r, p, _ := fixture(t)
			p.receipt = deviceclient.ColdReceipt{State: "pending"}
			done, e := r.Step(t.Context(), "2026-04-03", "2026-04-01")
			if e != nil || done {
				t.Fatal(done, e)
			}
			days, _ := r.Local.HistoryDays(t.Context())
			generation := days[0].Generation
			if e := r.Local.ClearHistoryRetry(t.Context(), "2026-04-01"); e != nil {
				t.Fatal(e)
			}
			p.receipt = deviceclient.ColdReceipt{State: "rejected", Reason: reason}
			done, e = r.Step(t.Context(), "2026-04-03", "2026-04-01")
			if reason == "invalid" {
				if e == nil {
					t.Fatal("invalid rejection hidden")
				}
				return
			}
			if reason == "day_still_hot" && !errors.Is(e, ErrDayHot) || reason == "checksum_mismatch" && !errors.Is(e, ErrChecksum) || reason == "superseded" && e != nil || done != (reason == "superseded") {
				t.Fatal(done, e)
			}
			if reason != "superseded" {
				if e := r.Local.ClearHistoryRetry(t.Context(), "2026-04-01"); e != nil {
					t.Fatal(e)
				}
				p.receipt = deviceclient.ColdReceipt{State: "applied"}
				_, e = r.Step(t.Context(), "2026-04-03", "2026-04-01")
				if e != nil {
					t.Fatal(e)
				}
				days, _ = r.Local.HistoryDays(t.Context())
				if days[0].Generation == generation || p.reads != 2 {
					t.Fatal("did not reread rejected day")
				}
			}
		})
	}
}
func TestTwelveMonthSyntheticERPAndCoverage(t *testing.T) {
	r, p, _ := fixture(t)
	r.Capture = func(ctx context.Context, day string, consume func([]rawsales.Row) error) (bool, error) {
		p.reads++
		id := fmt.Sprint(p.reads)
		stamp := day + " 10:00:00"
		filial := "4"
		e := consume([]rawsales.Row{{Movement: &id, LocalTime: &stamp, Filial: &filial}})
		return e == nil, e
	}
	today, from := "2026-04-05", "2025-04-01"
	d, _ := time.Parse(time.DateOnly, today)
	f, _ := time.Parse(time.DateOnly, from)
	expected := int(d.AddDate(0, 0, -2).Sub(f)/(24*time.Hour)) + 1
	for i := 0; i < expected; i++ {
		if done, e := r.Step(t.Context(), today, from); e != nil || !done {
			t.Fatal(i, done, e)
		}
	}
	days, e := r.Local.HistoryDays(t.Context())
	if e != nil || len(days) != expected || p.reads != expected {
		t.Fatal(len(days), expected, e)
	}
	h, initial, e := Progress(today, from, "America/Sao_Paulo", days)
	if e != nil || initial || h.MonthsTarget != 12 || h.MonthsDone != 12 || h.Percent != 100 {
		t.Fatal(h, initial, e)
	}
	if done, e := r.Step(t.Context(), today, from); e != nil || done {
		t.Fatal(done, e)
	}
}
func TestPartsSplitByRowsAndBytesBeforeAnySend(t *testing.T) {
	r, p, _ := fixture(t)
	r.Capture = func(ctx context.Context, day string, consume func([]rawsales.Row) error) (bool, error) {
		rows := make([]rawsales.Row, 6001)
		for i := range rows {
			cells := [12]*string{}
			for col := range cells {
				s := fmt.Sprintf("%d-%d-%s", i, col, uuid.NewString())
				cells[col] = &s
			}
			stamp := day + " 10:00:00"
			id := fmt.Sprint(i + 1)
			cells[0] = &id
			cells[2] = &stamp
			rows[i] = spool.FromCells(cells)
		}
		if e := consume(rows); e != nil {
			return false, e
		}
		if p.calls != 0 {
			t.Fatal("sending during source read")
		}
		return true, nil
	}
	if done, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e != nil || !done || p.calls < 2 {
		t.Fatal(done, e, p.calls)
	}
}
func TestInterruptedReadIsNeverSent(t *testing.T) {
	r, p, _ := fixture(t)
	r.Capture = func(ctx context.Context, _ string, consume func([]rawsales.Row) error) (bool, error) {
		if e := consume(nil); e != nil {
			t.Fatal(e)
		}
		return false, errors.New("synthetic read interrupted")
	}
	if _, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e == nil || p.calls != 0 {
		t.Fatal(e, p.calls)
	}
	r.Capture = func(context.Context, string, func([]rawsales.Row) error) (bool, error) { return true, nil }
	if e := r.Local.ClearHistoryRetry(t.Context(), "2026-04-01"); e != nil {
		t.Fatal(e)
	}
	if done, e := r.Step(t.Context(), "2026-04-03", "2026-04-01"); e != nil || !done {
		t.Fatal(done, e)
	}
}
