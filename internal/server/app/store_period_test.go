package app

import "testing"

func TestStoreReportPreservesGaps(t *testing.T) {
	r := DashReport{From: "2026-04-01", To: "2026-04-02", MetricBasis: "store",
		Stores: []DashStore{{DashSnapshot: DashSnapshot{Days: []DashDay{
			{Date: "2026-04-01", Coverage: "partial", Net: stringValue("90"), Coupons: stringValue("4"), Quantity: stringValue("6")},
			{Date: "2026-04-02", Coverage: "none"},
		}}}}}
	populateDashReport(&r)
	m := r.Metrics
	if m.Net == nil || *m.Net != "90.0000" || m.Ticket == nil || *m.Ticket != "22.5000" ||
		m.Status != "partial" || m.Share != nil || m.CouponShare != nil || m.CMV != nil || m.Target != nil {
		t.Fatalf("unexpected store KPIs: %+v", m)
	}
	if len(r.Series) != 1 || r.Series[0].Status != "partial" || r.Series[0].Net == nil || *r.Series[0].Net != "90.0000" {
		t.Fatal("unexpected monthly total")
	}
}

func TestPreviousPeriodClampsCivilMonth(t *testing.T) {
	for _, tc := range [][4]string{
		{"2024-03-01", "2024-03-31", "2024-02-01", "2024-02-29"},
		{"2026-03-20", "2026-03-31", "2026-02-20", "2026-02-28"},
		{"2026-01-01", "2026-01-10", "2025-12-01", "2025-12-10"},
	} {
		if f, e, ok := previousPeriod(tc[0], tc[1]); !ok || f != tc[2] || e != tc[3] {
			t.Fatalf("%s–%s: %s–%s", tc[0], tc[1], f, e)
		}
	}
	if _, _, ok := previousPeriod("2026-03-30", "2026-03-31"); ok {
		t.Fatal("previous month has no matching start day")
	}
}
