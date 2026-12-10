package app

import (
	"context"
	"errors"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
	"testing"
)

func overviewFixture(net string) overviewInput {
	days := []DashDay{{Date: "2026-11-01", Coverage: "complete", Net: sp(net), Quantity: sp("6"), Coupons: sp("2"), DataAsOf: "2026-11-02T03:00:00Z"}, {Date: "2026-11-02", Coverage: "complete", Net: sp("0.0000"), Quantity: sp("0"), Coupons: sp("0"), DataAsOf: "2026-11-03T03:00:00Z"}}
	prior := append([]DashDay(nil), days...)
	prior[0].Date = "2026-10-01"
	prior[0].Net = sp("10.0000")
	prior[1].Date = "2026-10-02"
	return overviewInput{store: DashStore{ID: uuid.New(), Name: "Synthetic", Today: "2026-11-10", From: "2026-11-01", To: "2026-11-02", DashSnapshot: DashSnapshot{Days: days}}, previous: prior, sync: "ok"}
}
func TestOverviewBuildExactAndComparisons(t *testing.T) {
	a, b := overviewFixture("20.1234"), overviewFixture("30.0000")
	b.sync = "late"
	r := buildOverview("2026-11-01", "2026-11-02", []overviewInput{a, b})
	if *r.Totals.NetSales != "50.1234" || *r.Totals.Coupons != "4.0000" || *r.Totals.Ticket != "12.5309" || *r.Totals.ItemsPerCoupon != "3.0000" || r.StoresOK != 1 || r.StoresWithData != 2 || r.Coverage != "complete" {
		t.Fatal(r)
	}
	if r.Totals.Previous == nil || r.Changes == nil || *r.Changes.NetSales != "150.6170" || *r.Daily[0].PreviousNetSales != "20.0000" {
		t.Fatal("comparison", r)
	}
	if r.CompleteDays != 2 || *r.AverageDay != "25.0617" || r.BestDay.Day != "2026-11-01" || *r.Daily[1].NetSales != "0.0000" {
		t.Fatal("daily", r)
	}
	if r.CMV != nil || r.Margin != nil || r.Actions != nil || r.Categories != nil || r.Stores[0].ID != b.store.ID {
		t.Fatal("unavailable/sort")
	}
}
func TestOverviewHolesNeverBecomeZerosOrComparisons(t *testing.T) {
	a, b := overviewFixture("20.0000"), overviewFixture("30.0000")
	b.store.Days[0] = DashDay{Date: "2026-11-01", Coverage: "none"}
	b.previous = nil
	r := buildOverview("2026-11-01", "2026-11-03", []overviewInput{a, b})
	if r.Coverage != "partial" || r.Totals.Previous != nil || r.Changes != nil || r.Daily[0].PreviousNetSales != nil || r.Daily[0].Coverage != "partial" || r.Daily[0].StoresWithData != 1 || *r.Daily[0].NetSales != "20.0000" {
		t.Fatal(r)
	}
	if r.Daily[2].NetSales != nil || r.Daily[2].PreviousNetSales != nil || r.CompleteDays != 1 {
		t.Fatal("invented empty day", r.Daily)
	}
	a.store.Days = nil
	r = buildOverview("2026-11-01", "2026-11-02", []overviewInput{a})
	if r.Totals.NetSales != nil || r.BestDay != nil || r.AverageDay != nil || r.Coverage != "none" {
		t.Fatal("invented no-data", r)
	}
}
func TestOverviewReadAnonymousAndDateValidation(t *testing.T) {
	if _, e := NewOverview(nil, nil, nil).Read(context.Background(), "2026-11-01", "2026-11-30", nil); !errors.Is(e, auth.ErrForbidden) {
		t.Fatal(e)
	}
	for _, dates := range [][2]string{{"2026-11-01", "2026-12-01"}, {"2026-02-30", "2026-02-30"}, {"2026-11-02", "2026-11-01"}} {
		if ParseOverviewDates(dates[0], dates[1]) == nil {
			t.Fatal(dates)
		}
	}
}
