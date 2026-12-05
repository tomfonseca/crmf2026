package app

import (
	"math/big"
	"time"

	"github.com/google/uuid"
)

// Decimal strings remain exact across SQL, derivation and transport. No float64
// participates in an amount, coupon denominator or attainment calculation.
type DashMetrics struct {
	StoreCoupons   *string `json:"store_coupons"`
	StoreTicket    *string `json:"store_ticket"`
	CouponShare    *string `json:"coupon_share"`
	Status         string  `json:"status"`
	Net            *string `json:"net"`
	StoreNet       *string `json:"store_net"`
	Coupons        *string `json:"coupons"`
	Quantity       *string `json:"quantity"`
	Ticket         *string `json:"ticket"`
	UnitsPerCoupon *string `json:"units_per_coupon"`
	Share          *string `json:"share"`
	CMV            *string `json:"cmv"`
	Target         *string `json:"target"`
	Attainment     *string `json:"attainment"`
	Remaining      *string `json:"remaining"`
	DataAsOf       *string `json:"data_as_of"`
}
type DashMonth struct {
	Month string `json:"month"`
	DashMetrics
}
type DashGoal struct {
	StoreID    uuid.UUID `json:"store_id"`
	StoreName  string    `json:"store_name"`
	GroupKey   *string   `json:"group_key"`
	Label      *string   `json:"label"`
	Status     string    `json:"status"`
	Net        *string   `json:"net"`
	Quantity   *string   `json:"quantity"`
	Target     *string   `json:"target"`
	Attainment *string   `json:"attainment"`
	Remaining  *string   `json:"remaining"`
	Share      *string   `json:"share"`
}

func exact(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil
	}
	return r
}
func decimal(r *big.Rat) *string {
	if r == nil {
		return nil
	}
	s := r.FloatString(4)
	return &s
}
func quotient(n, d *string, percentage bool) *string {
	if n == nil || d == nil {
		return nil
	}
	a, b := exact(*n), exact(*d)
	if a == nil || b == nil || b.Sign() <= 0 {
		return nil
	}
	a.Quo(a, b)
	if percentage {
		a.Mul(a, big.NewRat(100, 1))
	}
	return decimal(a)
}
func difference(target, net *string) *string {
	if target == nil || net == nil {
		return nil
	}
	a, b := exact(*target), exact(*net)
	if a == nil || b == nil {
		return nil
	}
	a.Sub(a, b)
	if a.Sign() < 0 {
		a.SetInt64(0)
	}
	return decimal(a)
}
func approvedTarget(targets []DashTarget, from, to string) *string {
	// Overlapping candidates, even if one is validated, require reconciliation.
	if len(targets) != 1 || targets[0].Validation != "complete" || targets[0].From != from || targets[0].To != to {
		return nil
	}
	return &targets[0].Amount
}
func dayIsComplete(day DashDay, loc *time.Location) bool {
	start, e1 := time.ParseInLocation("2006-01-02", day.Date, loc)
	cf, e2 := time.Parse(time.RFC3339Nano, day.CoverageFrom)
	cu, e3 := time.Parse(time.RFC3339Nano, day.CoverageUntil)
	return e1 == nil && e2 == nil && e3 == nil && !start.AddDate(0, 0, 1).After(time.Now()) && !cf.After(start) && !cu.Before(start.AddDate(0, 0, 1)) && day.Coverage == "complete" && day.Net != nil && day.StoreNet != nil
}
func snapshotStatus(s DashStore) string {
	if s.Status == "seller_link_missing" || s.Status == "invalid" || s.Status == "unvalidated" {
		return s.Status
	}
	if len(s.Days) == 0 {
		return "not_received"
	}
	f, e1 := time.Parse("2006-01-02", s.From)
	t, e2 := time.Parse("2006-01-02", s.To)
	loc, e3 := time.LoadLocation(s.Timezone)
	if e1 != nil || e2 != nil || e3 != nil || len(s.Days) != int(t.Sub(f).Hours()/24)+1 {
		return "partial"
	}
	for _, day := range s.Days {
		if !dayIsComplete(day, loc) {
			return "partial"
		}
	}
	return "complete"
}
func dashMetrics(from, to string, stores []DashStore) DashMetrics {
	return periodMetrics(from, to, stores, false)
}

func storePeriodMetrics(stores []DashStore) DashMetrics {
	return periodMetrics("", "", stores, true)
}

func periodMetrics(from, to string, stores []DashStore, storeBasis bool) DashMetrics {
	m := DashMetrics{Status: "not_received"}
	sums := map[string]*big.Rat{}
	counts := map[string]int{}
	days := 0
	complete := len(stores) > 0
	costKnown := true
	targetKnown := len(stores) > 0
	targetSum := new(big.Rat)
	add := func(key string, value *string) {
		if value == nil {
			return
		}
		v := exact(*value)
		if v == nil {
			return
		}
		if sums[key] == nil {
			sums[key] = new(big.Rat)
		}
		sums[key].Add(sums[key], v)
		counts[key]++
	}
	for _, s := range stores {
		if storeBasis {
			status := storeCoverage(s.Days)
			if status == "partial" || m.Status == "not_received" {
				m.Status = status
			}
		} else {
			complete = complete && snapshotStatus(s) == "complete" && s.From == from && s.To == to
			target := approvedTarget(s.Targets, from, to)
			if target == nil {
				targetKnown = false
			} else {
				targetSum.Add(targetSum, exact(*target))
			}
		}
		for _, day := range s.Days {
			if storeBasis && day.Net == nil {
				continue
			}
			days++
			add("net", day.Net)
			add("store_net", day.StoreNet)
			add("store_coupons", day.StoreCoupons)
			add("coupons", day.Coupons)
			add("quantity", day.Quantity)
			add("cost", day.Cost)
			costKnown = costKnown && day.Cost != nil
			if day.Net != nil {
				if m.DataAsOf == nil {
					v := day.DataAsOf
					m.DataAsOf = &v
				} else {
					old, e1 := time.Parse(time.RFC3339Nano, *m.DataAsOf)
					v, e2 := time.Parse(time.RFC3339Nano, day.DataAsOf)
					if e1 == nil && e2 == nil && v.Before(old) {
						s := day.DataAsOf
						m.DataAsOf = &s
					}
				}
			}
		}
	}
	if !storeBasis && targetKnown {
		m.Target = decimal(targetSum)
	}
	m.StoreCoupons = decimal(sums["store_coupons"])
	m.Net = decimal(sums["net"])
	m.Coupons = decimal(sums["coupons"])
	m.Quantity = decimal(sums["quantity"])
	m.StoreNet = decimal(sums["store_net"])
	if !storeBasis && m.Net != nil {
		m.Status = "partial"
		if complete {
			m.Status = "complete"
		}
	}
	if counts["net"] == days && counts["coupons"] == days {
		m.Ticket = quotient(m.Net, m.Coupons, false)
	}
	if counts["quantity"] == days && counts["coupons"] == days {
		m.UnitsPerCoupon = quotient(m.Quantity, m.Coupons, false)
	}
	if !storeBasis && counts["net"] == days && counts["store_net"] == days {
		m.Share = quotient(m.Net, m.StoreNet, true)
	}
	if m.Status == "complete" && costKnown && counts["cost"] == days {
		m.CMV = quotient(decimal(sums["cost"]), m.Net, true)
	}
	if counts["store_net"] == days && counts["store_coupons"] == days {
		m.StoreTicket = quotient(m.StoreNet, m.StoreCoupons, false)
	}
	if !storeBasis && counts["coupons"] == days && counts["store_coupons"] == days {
		m.CouponShare = quotient(m.Coupons, m.StoreCoupons, true)
	}
	m.Attainment = quotient(m.Net, m.Target, true)
	if m.Status == "complete" {
		m.Remaining = difference(m.Target, m.Net)
	}
	return m
}
func populateDashReport(r *DashReport) {
	storeBasis := r.MetricBasis == "store"
	r.Metrics = periodMetrics(r.From, r.To, r.Stores, storeBasis)
	r.Series = []DashMonth{}
	r.Goals = []DashGoal{}
	from, _ := time.Parse("2006-01-02", r.From)
	to, _ := time.Parse("2006-01-02", r.To)
	for month := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC); !month.After(to); month = month.AddDate(0, 1, 0) {
		f := max(r.From, month.Format("2006-01-02"))
		t := min(r.To, month.AddDate(0, 1, -1).Format("2006-01-02"))
		stores := make([]DashStore, 0, len(r.Stores))
		for _, s := range r.Stores {
			part := s
			part.From = max(f, s.From)
			part.To = min(t, s.To)
			part.Days = []DashDay{}
			for _, day := range s.Days {
				if day.Date >= f && day.Date <= t {
					part.Days = append(part.Days, day)
				}
			}
			stores = append(stores, part)
		}
		metrics := periodMetrics(f, t, stores, storeBasis)
		r.Series = append(r.Series, DashMonth{Month: month.Format("2006-01"), DashMetrics: metrics})
	}
	if r.MetricBasis == "store" {
		return
	}
	for _, s := range r.Stores {
		metrics := dashMetrics(r.From, r.To, []DashStore{s})
		sum := new(big.Rat)
		for _, g := range s.Groups {
			sum.Add(sum, exact(g.Net))
		}
		groupState := metrics.Status
		if metrics.Net == nil || sum.Cmp(exact(*metrics.Net)) != 0 {
			groupState = "unavailable"
		}
		seen := map[string]bool{}
		build := func(key, label *string, net, quantity *string) {
			groupID := ""
			if key != nil {
				groupID = *key
			}
			seen[groupID] = true
			candidates := []DashTarget{}
			for _, target := range s.GroupTargets {
				if target.GroupKey != nil && key != nil && *target.GroupKey == *key {
					candidates = append(candidates, target)
				}
			}
			g := DashGoal{StoreID: s.ID, StoreName: s.Name, GroupKey: key, Label: label, Status: groupState, Target: approvedTarget(candidates, r.From, r.To)}
			if groupState != "unavailable" {
				g.Net = net
				g.Quantity = quantity
				g.Attainment = quotient(net, g.Target, true)
				g.Share = quotient(net, metrics.Net, true)
				if groupState == "complete" {
					g.Remaining = difference(g.Target, net)
				}
			}
			r.Goals = append(r.Goals, g)
		}
		for _, g := range s.Groups {
			build(g.GroupKey, g.Label, &g.Net, &g.Quantity)
		}
		for _, target := range s.GroupTargets {
			if target.GroupKey != nil && !seen[*target.GroupKey] {
				build(target.GroupKey, nil, nil, nil)
			}
		}
	}
	// Calendar-based pace/projection and colleague averages are intentionally not
	// derived from today's population, a guessed schedule or unvalidated targets.
}
