package app

import (
	"testing"
)

func stringValue(s string) *string { return &s }
func completeDashStore() DashStore {
	return DashStore{From: "2026-01-01", To: "2026-01-01", Timezone: "UTC", Status: "complete", SellerLinked: true, DashSnapshot: DashSnapshot{Days: []DashDay{{Date: "2026-01-01", Coverage: "complete", CoverageFrom: "2026-01-01T00:00:00Z", CoverageUntil: "2026-01-02T00:00:00Z", DataAsOf: "2026-01-02T01:00:00Z", Net: stringValue("10.1234"), StoreNet: stringValue("20.2468"), Coupons: stringValue("2"), Quantity: stringValue("3.5")}}, Targets: []DashTarget{{From: "2026-01-01", To: "2026-01-01", Amount: "20.0000", Validation: "complete"}}}}
}
func TestDashExactDerivationAndAbsence(t *testing.T) {
	s := completeDashStore()
	m := dashMetrics(s.From, s.To, []DashStore{s})
	for name, pair := range map[string][2]*string{"net": {m.Net, stringValue("10.1234")}, "ticket": {m.Ticket, stringValue("5.0617")}, "units": {m.UnitsPerCoupon, stringValue("1.7500")}, "share": {m.Share, stringValue("50.0000")}, "target": {m.Target, stringValue("20.0000")}, "attainment": {m.Attainment, stringValue("50.6170")}, "remaining": {m.Remaining, stringValue("9.8766")}} {
		if pair[0] == nil || *pair[0] != *pair[1] {
			t.Fatal("incorrect exact metric", name)
		}
	}
	if m.Status != "complete" || m.CMV != nil {
		t.Fatal("unknown cost was a full CMV")
	}
	s.Days[0].Cost = stringValue("3.0000")
	if m = dashMetrics(s.From, s.To, []DashStore{s}); m.CMV == nil {
		t.Fatal("validated complete cost unavailable")
	}
	s.Days[0].Coverage = "partial"
	m = dashMetrics(s.From, s.To, []DashStore{s})
	if m.Status != "partial" || m.Remaining != nil || m.CMV != nil {
		t.Fatal("partial data represented a full period")
	}
	s = completeDashStore()
	s.Days[0].CoverageUntil = "2026-01-01T12:00:00Z"
	if m = dashMetrics(s.From, s.To, []DashStore{s}); m.Status != "partial" {
		t.Fatal("a complete subwindow represented a whole day")
	}
	s = completeDashStore()
	s.Days[0].Net = stringValue("0.0000")
	s.Days[0].Coupons = stringValue("0")
	s.Days[0].StoreNet = stringValue("0.0000")
	m = dashMetrics(s.From, s.To, []DashStore{s})
	if m.Net == nil || *m.Net != "0.0000" || m.Ticket != nil || m.Share != nil || m.UnitsPerCoupon != nil {
		t.Fatal("known zero/division semantics")
	}
	s = completeDashStore()
	s.Days = nil
	s.Targets[0].Validation = "unvalidated"
	m = dashMetrics(s.From, s.To, []DashStore{s})
	if m.Net != nil || m.Target != nil || m.Status != "not_received" || m.DataAsOf != nil {
		t.Fatal("missing data was fabricated")
	}
	s = completeDashStore()
	s.Targets = append(s.Targets, s.Targets[0])
	if m = dashMetrics(s.From, s.To, []DashStore{s}); m.Target != nil {
		t.Fatal("ambiguous targets added together")
	}
	s = completeDashStore()
	s.Targets[0].From = "2025-12-31"
	if m = dashMetrics(s.From, s.To, []DashStore{s}); m.Target != nil {
		t.Fatal("cycle prorated implicitly")
	}
}
func TestDashAnnualSeriesAndGroupReconciliation(t *testing.T) {
	s := completeDashStore()
	s.Groups = []DashGroup{{GroupKey: stringValue("g"), Net: "10.1234", Quantity: "3.5000"}}
	s.GroupTargets = []DashTarget{{GroupKey: stringValue("g"), From: s.From, To: s.To, Amount: "15.0000", Validation: "complete"}}
	r := DashReport{From: s.From, To: s.To, Stores: []DashStore{s}}
	populateDashReport(&r)
	if len(r.Series) != 1 || r.Series[0].Month != "2026-01" || r.Series[0].Net == nil || len(r.Goals) != 1 || r.Goals[0].Net == nil || r.Goals[0].Target == nil {
		t.Fatal("derived chart/goal contract")
	}
	s.Groups[0].Net = "9.0000"
	r.Stores = []DashStore{s}
	populateDashReport(&r)
	if r.Goals[0].Net != nil || r.Goals[0].Status != "unavailable" || r.Metrics.Net == nil {
		t.Fatal("non-reconciled groups appeared complete or hid valid daily metrics")
	}
	s.From = "2025-12-01"
	s.To = "2026-02-28"
	r.From = s.From
	r.To = s.To
	r.Stores = []DashStore{s}
	populateDashReport(&r)
	if len(r.Series) != 3 || r.Series[0].Net != nil || r.Series[2].Net != nil || r.Series[1].Net == nil || r.Series[1].Status != "partial" {
		t.Fatal("empty months were zero-filled or coverage ignored")
	}
}
