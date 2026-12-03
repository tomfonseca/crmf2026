package app

import "github.com/google/uuid"

func (r *ReceivedSalesReader) enabled() bool {
	return r != nil && r.pools != nil && (r.batch != uuid.Nil || r.latest)
}

// The explicit prototype selection exposes only this approved store batch,
// never a personal attribution or unrestricted historical data.
func applyReceivedStore(s *DashStore, received *ReceivedSales, from, to string) {
	s.From, s.To = from, to
	s.ReceivedSales = received
	s.Days = []DashDay{}
	s.Status = "not_received"
	if received == nil {
		return
	}
	if received.State != "processed_unvalidated" {
		s.Status = "invalid"
		return
	}
	if received.Date < from || received.Date > to {
		return
	}
	state, validation := "processed", "unvalidated"
	s.SalesState, s.SalesValidation = &state, &validation
	s.Status = "unvalidated"
	s.Days = []DashDay{{Date: received.Date, Coverage: "partial", DataAsOf: received.DataAsOf,
		Net: &received.Net, StoreNet: &received.Net, Quantity: &received.Quantity,
		Coupons: &received.Coupons, StoreCoupons: &received.Coupons}}
}
func storeBasisMetrics(m DashMetrics) DashMetrics {
	// Store/store would misleadingly manufacture 100% personal participation.
	m.Share, m.CouponShare = nil, nil
	return m
}
