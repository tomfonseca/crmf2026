package app

import (
	"github.com/google/uuid"
	"testing"
)

func TestReceivedBatchFeedsExistingMetrics(t *testing.T) {
	r := DashReport{From: "2026-04-01", To: "2026-04-30"}
	s := DashStore{ID: uuid.New(), From: r.From, To: r.To, Timezone: "America/Sao_Paulo"}
	received := &ReceivedSales{State: "processed_unvalidated", Date: "2026-04-01", Net: "90.0000", Quantity: "6.0000", Coupons: "4", DataAsOf: "2026-11-01T12:00:00Z"}
	applyReceivedStore(&s, received, r.From, r.To)
	r.MetricBasis = "store"
	r.Stores = []DashStore{s}
	populateDashReport(&r)
	if r.Metrics.Net == nil || *r.Metrics.Net != "90.0000" || r.Metrics.Ticket == nil || *r.Metrics.Ticket != "22.5000" || r.Metrics.Coupons == nil || *r.Metrics.Coupons != "4.0000" {
		t.Fatalf("native metrics empty: %+v", r.Metrics)
	}
	if r.Metrics.Status != "partial" || r.Metrics.Share != nil || r.Metrics.CouponShare != nil || r.Metrics.CMV != nil || r.Metrics.Target != nil || s.SellerLinked {
		t.Fatal("fabricated personal attribution or validation")
	}
	if len(r.Series) != 1 || r.Series[0].Net == nil || *r.Series[0].Net != "90.0000" || r.Series[0].Share != nil {
		t.Fatal("native series not populated")
	}
	for _, date := range []string{"2026-03-01", "2026-04-02", "2026-05-01"} {
		other := DashStore{}
		applyReceivedStore(&other, received, date, date)
		if len(other.Days) != 0 {
			t.Fatal("received batch ignored date filters")
		}
	}
}
