package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
)

func sp(s string) *string { return &s }

func saoPaulo(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestDashTodayWindowUsesStoreZoneAcrossMidnight(t *testing.T) {
	loc := saoPaulo(t)
	// 02:30Z is still 23:30 of the previous civil day in Sao Paulo (UTC-3).
	w := newDashTodayWindow(time.Date(2026, 12, 10, 2, 30, 0, 0, time.UTC), loc, "America/Sao_Paulo")
	if w.Today != "2026-12-09" || w.Previous != "2026-12-02" {
		t.Fatal("wrong civil dates", w.Today, w.Previous)
	}
	if !w.TodayStart.Equal(time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)) ||
		!w.PreviousStart.Equal(time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)) ||
		!w.PreviousEnd.Equal(time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC)) ||
		!w.PreviousCut.Equal(time.Date(2026, 12, 3, 2, 30, 0, 0, time.UTC)) {
		t.Fatal("wrong instants", w)
	}
	// One hour later the local day has turned.
	w = newDashTodayWindow(time.Date(2026, 12, 10, 3, 30, 0, 0, time.UTC), loc, "America/Sao_Paulo")
	if w.Today != "2026-12-10" || w.Previous != "2026-12-03" || !w.PreviousCut.Equal(time.Date(2026, 12, 3, 3, 30, 0, 0, time.UTC)) {
		t.Fatal("day did not turn in store zone", w.Today)
	}
	// UTC would still be the same day as the server; the store must not follow it.
	utc := newDashTodayWindow(time.Date(2026, 12, 10, 2, 30, 0, 0, time.UTC), time.UTC, "UTC")
	if utc.Today != "2026-12-10" {
		t.Fatal(utc.Today)
	}
}

func todayWindow(t *testing.T, hour, min int) DashTodayWindow {
	t.Helper()
	// 2026-12-09 is a Wednesday; D-7 is Wednesday 2026-12-02.
	return newDashTodayWindow(time.Date(2026, 12, 9, hour+3, min, 0, 0, time.UTC), saoPaulo(t), "America/Sao_Paulo")
}

func hourOf(t *testing.T, s DashTodayStore, h int) DashTodayHour {
	t.Helper()
	for _, x := range s.Hours {
		if x.Hour == h {
			return x
		}
	}
	t.Fatal("missing hour", h)
	return DashTodayHour{}
}

func TestBuildDashTodayStoreNominal(t *testing.T) {
	w := todayWindow(t, 10, 30)
	asOf := w.AsOf.Add(-2 * time.Minute)
	last := w.AsOf.Add(-9 * time.Minute)
	s := BuildDashTodayStore(uuid.New(), "Loja sintética", w, "2026-06-01", DashTodayRaw{
		HourlyNet:         map[int]string{8: "40.0000", 10: "80.0000", 5: "7.0000"},
		PreviousHourlyNet: map[int]string{8: "50.0000", 10: "30.0000", 15: "99.0000"},
		Net:               sp("127.0000"), Coupons: sp("4"),
		PreviousNet: sp("100.0000"), PreviousCoupons: sp("5"),
		LastSaleAt: &last, PreviousCoverage: "complete", AggDataAsOf: &asOf, LastReceivedAt: &asOf,
		TodayCoverageFrom: &w.TodayStart, TodayCoverageUntil: &asOf,
	})
	k := s.KPIs
	if *k.Ticket != "31.7500" || *k.PreviousTicket != "20.0000" {
		t.Fatal("ticket", *k.Ticket, *k.PreviousTicket)
	}
	if *k.NetChange != "27.0000" || *k.CouponsChange != "-20.0000" || *k.TicketChange != "58.7500" {
		t.Fatal("variations", *k.NetChange, *k.CouponsChange, *k.TicketChange)
	}
	if len(s.Hours) != 16 || s.Hours[0].Hour != 7 || s.Hours[15].Hour != 22 {
		t.Fatal("hour window")
	}
	if h := hourOf(t, s, 10); !h.InProgress || *h.Net != "80.0000" || *h.PreviousNet != "30.0000" {
		t.Fatal("current hour", h)
	}
	if h := hourOf(t, s, 9); h.InProgress || h.Net == nil || *h.Net != "0.0000" {
		t.Fatal("past hour covered by delivered data and without rows is a proven zero")
	}
	if h := hourOf(t, s, 11); h.Net != nil || h.PreviousNet == nil || *h.PreviousNet != "0.0000" {
		t.Fatal("future hour must be null; complete D-7 hour without rows is zero", h)
	}
	if h := hourOf(t, s, 15); h.Net != nil || *h.PreviousNet != "99.0000" {
		t.Fatal("future hour shows D-7 line only", h)
	}
	if s.OutsideWindowNet == nil || *s.OutsideWindowNet != "7.0000" {
		t.Fatal("outside window net")
	}
	if s.Today != "2026-12-09" || s.Previous != "2026-12-02" || s.PreviousCoverage != "complete" || s.Freshness.State != FreshnessOK {
		t.Fatal("metadata", s.Today, s.Freshness.State)
	}
}

func TestBuildDashTodayStoreWithoutPreviousCoverageNeverCompares(t *testing.T) {
	for _, cov := range []string{"none", "partial"} {
		w := todayWindow(t, 10, 30)
		asOf := w.AsOf
		s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", DashTodayRaw{
			HourlyNet: map[int]string{10: "10.0000"}, PreviousHourlyNet: map[int]string{10: "5.0000"},
			Net: sp("10.0000"), Coupons: sp("1"), PreviousNet: sp("5.0000"), PreviousCoupons: sp("1"),
			PreviousCoverage: cov, AggDataAsOf: &asOf, LastReceivedAt: &asOf,
		})
		k := s.KPIs
		if k.PreviousNet != nil || k.PreviousCoupons != nil || k.PreviousTicket != nil || k.NetChange != nil || k.CouponsChange != nil || k.TicketChange != nil {
			t.Fatal("comparison invented for coverage", cov)
		}
		for _, h := range s.Hours {
			if h.PreviousNet != nil {
				t.Fatal("previous hour invented", cov, h.Hour)
			}
		}
		if *k.Net != "10.0000" || *k.Ticket != "10.0000" {
			t.Fatal("today KPIs must survive")
		}
	}
}

func TestBuildDashTodayStorePreviousBeforePlanHistory(t *testing.T) {
	w := todayWindow(t, 10, 30)
	s := BuildDashTodayStore(uuid.New(), "x", w, "2026-12-03", DashTodayRaw{PreviousCoverage: "complete", PreviousNet: sp("5.0000"), PreviousCoupons: sp("1")})
	if s.PreviousCoverage != "outside_plan" || s.KPIs.PreviousNet != nil || s.KPIs.NetChange != nil {
		t.Fatal("compared beyond the plan history")
	}
}

func TestBuildDashTodayStoreNoDataIsExplicit(t *testing.T) {
	w := todayWindow(t, 10, 30)
	s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", DashTodayRaw{PreviousCoverage: "none"})
	k := s.KPIs
	if k.Net != nil || k.Coupons != nil || k.Ticket != nil || k.LastSaleAt != nil || k.NetChange != nil || s.OutsideWindowNet != nil {
		t.Fatal("zero invented without data")
	}
	for _, h := range s.Hours {
		if h.Net != nil || h.PreviousNet != nil {
			t.Fatal("hour invented without data", h.Hour)
		}
	}
	if s.Freshness.State != FreshnessNoData || s.Freshness.LastReceivedAt != nil || s.Freshness.AgeSeconds != nil || s.Freshness.DataAsOf != nil {
		t.Fatal("freshness", s.Freshness)
	}
}

func TestBuildDashTodayStoreZeroCouponsAndCompleteEmptyPrevious(t *testing.T) {
	w := todayWindow(t, 10, 30)
	asOf := w.AsOf
	// Net 0 with 0 coupons is impossible from rows, but ticket must still be null.
	s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", DashTodayRaw{Net: sp("5.0000"), Coupons: sp("0"), PreviousCoverage: "complete", AggDataAsOf: &asOf})
	if s.KPIs.Ticket != nil {
		t.Fatal("ticket without coupons")
	}
	// Complete D-7 without sold rows: proven zero base, so no percentage.
	if s.KPIs.PreviousNet == nil || *s.KPIs.PreviousNet != "0.0000" || *s.KPIs.PreviousCoupons != "0" || s.KPIs.NetChange != nil || s.KPIs.PreviousTicket != nil {
		t.Fatal("empty complete previous day", s.KPIs)
	}
}

func TestBuildDashTodayPastHourWithoutDeliveredDataIsNull(t *testing.T) {
	w := todayWindow(t, 12, 0)
	stale := w.TodayStart.Add(9*time.Hour + 10*time.Minute) // delivered up to 09:10 local
	s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", DashTodayRaw{HourlyNet: map[int]string{8: "1.0000"}, Net: sp("1.0000"), Coupons: sp("1"), PreviousCoverage: "none", AggDataAsOf: &stale, LastReceivedAt: &stale, TodayCoverageFrom: &w.TodayStart, TodayCoverageUntil: &stale})
	if h := hourOf(t, s, 8); h.Net == nil || *h.Net != "1.0000" {
		t.Fatal(h)
	}
	if h := hourOf(t, s, 9); h.Net != nil {
		t.Fatal("hour 09 not fully delivered must be null")
	}
	if h := hourOf(t, s, 11); h.Net != nil {
		t.Fatal("hour after delivery must be null")
	}
	if s.Freshness.State != FreshnessStale || *s.Freshness.AgeSeconds <= int64(DashTodayStaleAfter.Seconds()) {
		t.Fatal("stale freshness", s.Freshness)
	}
}

func TestDashTodayProcessingTimeDoesNotProveEmptyHours(t *testing.T) {
	w := todayWindow(t, 12, 0)
	processed := w.AsOf
	raw := DashTodayRaw{AggDataAsOf: &processed, LastReceivedAt: &processed}
	for _, from := range []*time.Time{nil, &w.TodayStart} {
		raw.TodayCoverageFrom = from // an incomplete interval is not evidence either
		s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", raw)
		for _, h := range s.Hours {
			if h.Net != nil {
				t.Fatal("processing time invented zero for hour", h.Hour)
			}
		}
	}
	// An interval starting in the middle of an hour does not cover that hour.
	from := w.TodayStart.Add(8*time.Hour + 30*time.Minute)
	raw.TodayCoverageFrom, raw.TodayCoverageUntil = &from, &processed
	s := BuildDashTodayStore(uuid.New(), "x", w, "2026-06-01", raw)
	if hourOf(t, s, 8).Net != nil || hourOf(t, s, 9).Net == nil {
		t.Fatal("empty hours must be fully contained in coverage")
	}
}

func TestDashTodayFreshnessThreshold(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		age   time.Duration
		state string
	}{{time.Minute, FreshnessOK}, {DashTodayStaleAfter, FreshnessOK}, {DashTodayStaleAfter + time.Second, FreshnessStale}} {
		at := now.Add(-c.age)
		if f := dashTodayFreshness(now, DashTodayRaw{LastReceivedAt: &at}); f.State != c.state {
			t.Fatal(c.age, f.State)
		}
	}
	future := now.Add(time.Hour) // clock skew never yields a negative age
	if f := dashTodayFreshness(now, DashTodayRaw{LastReceivedAt: &future}); *f.AgeSeconds != 0 {
		t.Fatal("negative age")
	}
}

func TestBuildDashTodayNetwork(t *testing.T) {
	w := todayWindow(t, 10, 30)
	asOf := w.AsOf
	mk := func(name string, net, coupons, prevNet, prevCoupons *string, hour string, cov string, lastSale time.Time) DashTodayStore {
		raw := DashTodayRaw{Net: net, Coupons: coupons, PreviousNet: prevNet, PreviousCoupons: prevCoupons, PreviousCoverage: cov, AggDataAsOf: &asOf, LastReceivedAt: &asOf}
		if net == nil {
			raw.AggDataAsOf = nil // no sold rows today means no aggregate row either
		} else {
			raw.HourlyNet = map[int]string{10: hour}
			raw.LastSaleAt = &lastSale
		}
		return BuildDashTodayStore(uuid.New(), name, w, "2026-06-01", raw)
	}
	a := mk("A", sp("100.0000"), sp("2"), sp("50.0000"), sp("1"), "100.0000", "complete", asOf.Add(-5*time.Minute))
	b := mk("B", sp("50.0000"), sp("3"), sp("50.0000"), sp("2"), "50.0000", "complete", asOf.Add(-1*time.Minute))
	n := BuildDashTodayNetwork([]DashTodayStore{a, b})
	if *n.KPIs.Net != "150.0000" || *n.KPIs.Coupons != "5" || *n.KPIs.Ticket != "30.0000" || *n.KPIs.NetChange != "50.0000" || *n.KPIs.CouponsChange != "66.6667" {
		t.Fatal("network totals", *n.KPIs.Net, *n.KPIs.Coupons, *n.KPIs.NetChange)
	}
	if n.LastSale == nil || n.LastSale.StoreName != "B" || n.StoresWithData != 2 || n.StoresTotal != 2 {
		t.Fatal("last sale / counts")
	}
	for _, h := range n.Hours {
		if h.Hour == 10 && (*h.Net != "150.0000" || !h.InProgress) {
			t.Fatal("network hour", h)
		}
		if h.Hour == 12 && h.Net != nil {
			t.Fatal("network future hour must be null")
		}
	}
	// A store without data: totals use the others but the comparison is withheld.
	c := mk("C", nil, nil, nil, nil, "", "none", time.Time{})
	n = BuildDashTodayNetwork([]DashTodayStore{a, b, c})
	if *n.KPIs.Net != "150.0000" || n.StoresWithData != 2 || n.StoresTotal != 3 || n.KPIs.NetChange != nil || n.KPIs.PreviousNet != nil {
		t.Fatal("partial network must not compare", n.KPIs)
	}
	for _, h := range n.Hours {
		if h.PreviousNet != nil {
			t.Fatal("partial network compared unlike store sets", h.Hour)
		}
	}
	// Nobody has data: everything is null, not zero.
	n = BuildDashTodayNetwork([]DashTodayStore{c})
	if n.KPIs.Net != nil || n.KPIs.Coupons != nil || n.KPIs.Ticket != nil || n.LastSale != nil || n.KPIs.LastSaleAt != nil {
		t.Fatal("network zero invented")
	}
	for _, h := range n.Hours {
		if h.Net != nil || h.PreviousNet != nil {
			t.Fatal("network hour invented")
		}
	}
	if n = BuildDashTodayNetwork(nil); n.KPIs.Net != nil || n.KPIs.NetChange != nil || len(n.Hours) != 16 {
		t.Fatal("empty network")
	}
}

func TestPctChange(t *testing.T) {
	if pctChange(sp("10"), sp("0")) != nil || pctChange(sp("10"), sp("-1")) != nil || pctChange(nil, sp("1")) != nil || pctChange(sp("1"), nil) != nil {
		t.Fatal("non-positive/missing base must be null")
	}
	if v := pctChange(sp("0.0000"), sp("10")); v == nil || *v != "-100.0000" {
		t.Fatal("real zero today is a real -100%")
	}
}

func TestDashTodayRequiresTenantPrincipal(t *testing.T) {
	if _, err := NewDashToday(nil, nil).Read(context.Background(), uuid.Nil); !errors.Is(err, auth.ErrForbidden) {
		t.Fatal("anonymous today")
	}
}
