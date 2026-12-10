package app

import (
	"context"
	"math/big"
	"slices"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Dash "Hoje" (D03). Read-only view over data already in the tenant database.
//
// Honest limits of this read model (see docs/implementation/dash-today.md):
//   - It is NOT real time. The numbers are what the agent has delivered so far;
//     DashTodayFreshness.DataAsOf/LastReceivedAt say how far that is.
//   - movment.data_hora may be the item time or the receipt-closing time and a
//     receipt can cross the hour boundary. Each row is attributed to the hour of
//     its own sold_at; coupons are distinct per period, never summed by hour.
//   - Cancellations after delivery change old rows; today's figures may move
//     until the next re-read.
//   - Without complete D-7 coverage every comparison is null, never zero.

const (
	// DashTodayFirstHour/LastHour bound the "Venda por hora" chart (inclusive).
	DashTodayFirstHour = 7
	DashTodayLastHour  = 22
	// DashTodayStaleAfter is the age of the last sales delivery after which the
	// store is reported "stale". It is a flat threshold: it does not know store
	// opening hours, so overnight a store is expected to read "stale".
	DashTodayStaleAfter = 30 * time.Minute
	// DashTodayComparisonDays is the comparison offset: same weekday last week.
	DashTodayComparisonDays = 7
)

const (
	FreshnessOK     = "ok"
	FreshnessStale  = "stale"
	FreshnessNoData = "no_data"
)

type DashTodayKPIs struct {
	Net        *string `json:"net"`
	Coupons    *string `json:"coupons"`
	Ticket     *string `json:"ticket"`
	LastSaleAt *string `json:"last_sale_at"`
	// Previous* is D-7 up to the same local time of day; null without complete
	// D-7 coverage. *Change is a percentage, null when the base is not positive.
	PreviousNet     *string `json:"previous_net"`
	PreviousCoupons *string `json:"previous_coupons"`
	PreviousTicket  *string `json:"previous_ticket"`
	NetChange       *string `json:"net_change"`
	CouponsChange   *string `json:"coupons_change"`
	TicketChange    *string `json:"ticket_change"`
}
type DashTodayHour struct {
	Hour int `json:"hour"`
	// Net is null for future hours and for past hours not proven by delivered data.
	Net         *string `json:"net"`
	InProgress  bool    `json:"in_progress"`
	PreviousNet *string `json:"previous_net"`
}
type DashTodayFreshness struct {
	State          string  `json:"state"`
	LastReceivedAt *string `json:"last_received_at"`
	DataAsOf       *string `json:"data_as_of"`
	AgeSeconds     *int64  `json:"age_seconds"`
	StaleAfterSecs int     `json:"stale_after_seconds"`
}
type DashTodayLastSale struct {
	At        string    `json:"at"`
	StoreID   uuid.UUID `json:"store_id"`
	StoreName string    `json:"store_name"`
}
type DashTodayStore struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
	Today    string    `json:"today"`
	// Previous is the D-7 civil date; PreviousCoverage is none|partial|complete,
	// or "outside_plan" when D-7 precedes the plan history.
	Previous         string `json:"previous"`
	PreviousCoverage string `json:"previous_coverage"`
	AsOf             string `json:"as_of"`
	DashTodayCore
}
type DashTodayCore struct {
	KPIs      DashTodayKPIs      `json:"kpis"`
	Hours     []DashTodayHour    `json:"hours"`
	Freshness DashTodayFreshness `json:"freshness"`
	// OutsideWindowNet is today's net sold outside the chart hours, so the chart
	// can be reconciled with the KPI. Null when nothing was sold there.
	OutsideWindowNet *string `json:"outside_window_net"`
}
type DashTodayNetwork struct {
	StoresTotal    int                `json:"stores_total"`
	StoresWithData int                `json:"stores_with_data"`
	StoresStale    int                `json:"stores_stale"`
	LastSale       *DashTodayLastSale `json:"last_sale,omitempty"`
	KPIs           DashTodayKPIs      `json:"kpis"`
	Hours          []DashTodayHour    `json:"hours"`
}
type DashToday struct {
	// Realtime is always false: this is delivered data, not a live feed.
	Realtime bool `json:"realtime"`
	// Network is present only when no store filter was given.
	Network *DashTodayNetwork `json:"network,omitempty"`
	Stores  []DashTodayStore  `json:"stores"`
}

// DashTodayRaw is what the database says about one store; zero values are
// meaningless, use the pointers/flags.
type DashTodayRaw struct {
	HourlyNet         map[int]string // local hour (0-23) -> today net (rows only)
	PreviousHourlyNet map[int]string // same for the D-7 day
	Net, Coupons      *string        // today up to as_of; nil when no rows
	PreviousNet       *string        // D-7 up to the same time of day; nil when no rows
	PreviousCoupons   *string
	LastSaleAt        *time.Time
	PreviousCoverage  string // none|partial|complete
	AggDataAsOf       *time.Time
	LastReceivedAt    *time.Time
	// Only an explicit complete coverage interval can prove an empty hour.
	TodayCoverageFrom  *time.Time
	TodayCoverageUntil *time.Time
}

// DashTodayReader is the narrow database port, replaceable in tests.
type DashTodayReader interface {
	ReadToday(ctx context.Context, tx pgx.Tx, store uuid.UUID, w DashTodayWindow) (DashTodayRaw, error)
}

// DashTodayWindow holds the instants of one store's day, in its own time zone.
type DashTodayWindow struct {
	Zone                                    string
	Today, Previous                         string // civil dates
	TodayStart, AsOf                        time.Time
	PreviousStart, PreviousCut, PreviousEnd time.Time
}

func newDashTodayWindow(now time.Time, loc *time.Location, zone string) DashTodayWindow {
	l := now.In(loc)
	y, m, d := l.Date()
	prev := func(off int, h, mi, s, ns int) time.Time { return time.Date(y, m, d-off, h, mi, s, ns, loc) }
	return DashTodayWindow{
		Zone: zone, Today: l.Format(time.DateOnly),
		Previous:   prev(DashTodayComparisonDays, 0, 0, 0, 0).Format(time.DateOnly),
		TodayStart: prev(0, 0, 0, 0, 0), AsOf: now,
		PreviousStart: prev(DashTodayComparisonDays, 0, 0, 0, 0),
		PreviousCut:   prev(DashTodayComparisonDays, l.Hour(), l.Minute(), l.Second(), l.Nanosecond()),
		PreviousEnd:   prev(DashTodayComparisonDays-1, 0, 0, 0, 0),
	}
}

type PgxDashTodayReader struct{}

func (PgxDashTodayReader) ReadToday(ctx context.Context, tx pgx.Tx, store uuid.UUID, w DashTodayWindow) (DashTodayRaw, error) {
	raw := DashTodayRaw{HourlyNet: map[int]string{}, PreviousHourlyNet: map[int]string{}}
	// Only 'sold' rows, the same subset agg_store_day uses. business_date narrows
	// to the index; sold_at (store zone) decides the hour and the cut.
	rows, err := tx.Query(ctx, `SELECT CASE WHEN sold_at>=$2 THEN 0 ELSE 1 END,
 EXTRACT(HOUR FROM sold_at AT TIME ZONE $8)::int, sum(net_amount)::text
 FROM fact_sale_item WHERE store_id=$1 AND status='sold' AND business_date BETWEEN $6::date AND $7::date
 AND ((sold_at>=$2 AND sold_at<=$3) OR (sold_at>=$4 AND sold_at<$5))
 GROUP BY 1,2`, store, w.TodayStart, w.AsOf, w.PreviousStart, w.PreviousEnd, w.Previous, w.Today, w.Zone)
	if err != nil {
		return raw, err
	}
	for rows.Next() {
		var day, hour int
		var net string
		if err = rows.Scan(&day, &hour, &net); err != nil {
			rows.Close()
			return raw, err
		}
		if day == 0 {
			raw.HourlyNet[hour] = net
		} else {
			raw.PreviousHourlyNet[hour] = net
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return raw, err
	}
	// Totals: DISTINCT receipts per period (a receipt may span several hours).
	var coupons, prevCoupons int64
	if err = tx.QueryRow(ctx, `SELECT
 sum(net_amount) FILTER (WHERE sold_at>=$2 AND sold_at<=$3)::text,
 count(DISTINCT source_sale_key) FILTER (WHERE sold_at>=$2 AND sold_at<=$3),
 max(sold_at) FILTER (WHERE sold_at>=$2 AND sold_at<=$3),
 sum(net_amount) FILTER (WHERE sold_at>=$4 AND sold_at<=$5)::text,
 count(DISTINCT source_sale_key) FILTER (WHERE sold_at>=$4 AND sold_at<=$5)
 FROM fact_sale_item WHERE store_id=$1 AND status='sold' AND business_date BETWEEN $6::date AND $7::date`,
		store, w.TodayStart, w.AsOf, w.PreviousStart, w.PreviousCut, w.Previous, w.Today).
		Scan(&raw.Net, &coupons, &raw.LastSaleAt, &raw.PreviousNet, &prevCoupons); err != nil {
		return raw, err
	}
	if raw.Net != nil {
		s := big.NewInt(coupons).String()
		raw.Coupons = &s
	}
	if raw.PreviousNet != nil {
		s := big.NewInt(prevCoupons).String()
		raw.PreviousCoupons = &s
	}
	var cov *string
	if err = tx.QueryRow(ctx, `SELECT
 (SELECT status FROM store_day_coverage WHERE store_id=$1 AND business_date=$2::date),
 (SELECT data_as_of FROM agg_store_day WHERE store_id=$1 AND business_date=$3::date),
 (SELECT last_received_at FROM store_dataset_status WHERE store_id=$1 AND dataset='sales'),
 (SELECT coverage_from FROM store_day_coverage WHERE store_id=$1 AND business_date=$3::date AND status='complete'),
 (SELECT coverage_until FROM store_day_coverage WHERE store_id=$1 AND business_date=$3::date AND status='complete')`,
		store, w.Previous, w.Today).Scan(&cov, &raw.AggDataAsOf, &raw.LastReceivedAt, &raw.TodayCoverageFrom, &raw.TodayCoverageUntil); err != nil {
		return raw, err
	}
	raw.PreviousCoverage = "none"
	if cov != nil {
		raw.PreviousCoverage = *cov
	}
	return raw, nil
}

type DashTodayService struct {
	control control.DBTX
	pools   TenantPools
	reader  DashTodayReader
	now     func() time.Time
}

func NewDashToday(db control.DBTX, pools TenantPools) *DashTodayService {
	return &DashTodayService{control: db, pools: pools, reader: PgxDashTodayReader{}, now: time.Now}
}

// WithClock replaces the clock; for tests.
func (s *DashTodayService) WithClock(now func() time.Time) *DashTodayService {
	c := *s
	c.now = now
	return &c
}

func (s *DashTodayService) Read(ctx context.Context, selected uuid.UUID) (DashToday, error) {
	scope, ok := auth.Principal(ctx)
	if !ok || scope.Realm() != auth.Tenant {
		return DashToday{}, auth.ErrForbidden
	}
	if selected != uuid.Nil && scope.RequireStore(selected) != nil {
		return DashToday{}, auth.ErrStoreNotFound
	}
	limits, err := EffectiveLimits(ctx, s.control)
	if err != nil {
		return DashToday{}, err
	}
	if err = limits.RequireModule("core"); err != nil {
		return DashToday{}, err
	}
	if err = limits.RequireModule("realtime"); err != nil {
		return DashToday{}, err
	}
	if s.pools == nil {
		return DashToday{}, ErrPlanUnavailable
	}
	pool, err := s.pools.Pool(ctx)
	if err != nil {
		return DashToday{}, err
	}
	allowed := make([]pgtype.UUID, 0, len(scope.StoreIDs()))
	for _, id := range scope.StoreIDs() {
		allowed = append(allowed, pgtype.UUID{Bytes: id, Valid: true})
	}
	rows, err := control.New(s.control).DashboardStores(ctx, control.DashboardStoresParams{TenantID: pgtype.UUID{Bytes: scope.TenantID(), Valid: true}, StoreIds: allowed})
	if err != nil || len(rows) > 100 {
		return DashToday{}, ErrPlanUnavailable
	}
	now := s.now()
	history, err := historyFrom(now, limits.HistoryMonths())
	if err != nil {
		return DashToday{}, ErrPlanUnavailable
	}
	// One read-only snapshot for every store, so the network total is consistent.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return DashToday{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out := DashToday{Stores: []DashTodayStore{}}
	for _, r := range rows {
		id := uuid.UUID(r.ID.Bytes)
		if !slices.Contains(scope.StoreIDs(), id) || (selected != uuid.Nil && id != selected) {
			continue
		}
		loc, e := time.LoadLocation(r.Timezone)
		if e != nil || r.Timezone == "" || r.Timezone == "Local" {
			return DashToday{}, ErrPlanUnavailable
		}
		w := newDashTodayWindow(now, loc, r.Timezone)
		raw, e := s.reader.ReadToday(ctx, tx, id, w)
		if e != nil {
			return DashToday{}, ErrPlanUnavailable
		}
		out.Stores = append(out.Stores, BuildDashTodayStore(id, r.Name, w, history, raw))
	}
	if err = tx.Commit(ctx); err != nil {
		return DashToday{}, err
	}
	if selected != uuid.Nil && len(out.Stores) == 0 {
		return DashToday{}, auth.ErrStoreNotFound
	}
	if selected == uuid.Nil {
		out.Network = BuildDashTodayNetwork(out.Stores)
	}
	return out, nil
}

func pctChange(cur, prev *string) *string {
	if cur == nil || prev == nil {
		return nil
	}
	c, p := exact(*cur), exact(*prev)
	if c == nil || p == nil || p.Sign() <= 0 {
		return nil
	}
	c.Sub(c, p)
	return quotient(decimal(c), prev, true)
}

// BuildDashTodayStore derives the response for one store from raw rows. Pure.
func BuildDashTodayStore(id uuid.UUID, name string, w DashTodayWindow, history string, raw DashTodayRaw) DashTodayStore {
	s := DashTodayStore{ID: id, Name: name, Timezone: w.Zone, Today: w.Today, Previous: w.Previous, AsOf: w.AsOf.UTC().Format(time.RFC3339)}
	// The comparison needs a fully covered D-7 inside the plan history.
	compare := raw.PreviousCoverage == "complete" && w.Previous >= history
	s.PreviousCoverage = raw.PreviousCoverage
	if w.Previous < history {
		s.PreviousCoverage = "outside_plan"
	}
	k := &s.KPIs
	k.Net, k.Coupons = raw.Net, raw.Coupons
	k.Ticket = quotient(raw.Net, raw.Coupons, false) // null unless coupons > 0
	if raw.LastSaleAt != nil {
		v := raw.LastSaleAt.UTC().Format(time.RFC3339)
		k.LastSaleAt = &v
	}
	if compare {
		// A complete day with no sold rows is a proven zero, not missing data.
		zero := "0.0000"
		k.PreviousNet, k.PreviousCoupons = raw.PreviousNet, raw.PreviousCoupons
		if k.PreviousNet == nil {
			k.PreviousNet = &zero
			z := "0"
			k.PreviousCoupons = &z
		}
		k.PreviousTicket = quotient(k.PreviousNet, k.PreviousCoupons, false)
		k.NetChange = pctChange(k.Net, k.PreviousNet)
		k.CouponsChange = pctChange(k.Coupons, k.PreviousCoupons)
		k.TicketChange = pctChange(k.Ticket, k.PreviousTicket)
	}
	// Hours. Processing timestamps are not extraction watermarks. Only an
	// explicit complete interval can prove that an empty past hour is zero.
	local := w.AsOf.In(w.TodayStart.Location())
	cur := local.Hour()
	s.Hours = make([]DashTodayHour, 0, DashTodayLastHour-DashTodayFirstHour+1)
	for h := DashTodayFirstHour; h <= DashTodayLastHour; h++ {
		row := DashTodayHour{Hour: h, InProgress: h == cur}
		if h <= cur {
			if v, ok := raw.HourlyNet[h]; ok {
				row.Net = &v
			} else if h < cur && dashTodayHourCovered(w, raw, h) {
				z := "0.0000"
				row.Net = &z
			}
		}
		if compare {
			if v, ok := raw.PreviousHourlyNet[h]; ok {
				row.PreviousNet = &v
			} else {
				z := "0.0000"
				row.PreviousNet = &z
			}
		}
		s.Hours = append(s.Hours, row)
	}
	var outside *big.Rat
	for h, v := range raw.HourlyNet {
		if h < DashTodayFirstHour || h > DashTodayLastHour {
			if outside == nil {
				outside = new(big.Rat)
			}
			outside.Add(outside, exact(v))
		}
	}
	s.OutsideWindowNet = decimal(outside)
	s.Freshness = dashTodayFreshness(w.AsOf, raw)
	return s
}

func dashTodayHourCovered(w DashTodayWindow, raw DashTodayRaw, hour int) bool {
	if raw.TodayCoverageFrom == nil || raw.TodayCoverageUntil == nil {
		return false
	}
	local := w.AsOf.In(w.TodayStart.Location())
	y, m, d := local.Date()
	start := time.Date(y, m, d, hour, 0, 0, 0, local.Location())
	end := time.Date(y, m, d, hour+1, 0, 0, 0, local.Location())
	return !start.Before(*raw.TodayCoverageFrom) && !end.After(*raw.TodayCoverageUntil)
}

func dashTodayFreshness(now time.Time, raw DashTodayRaw) DashTodayFreshness {
	f := DashTodayFreshness{State: FreshnessNoData, StaleAfterSecs: int(DashTodayStaleAfter.Seconds())}
	if raw.AggDataAsOf != nil {
		v := raw.AggDataAsOf.UTC().Format(time.RFC3339)
		f.DataAsOf = &v
	}
	if raw.LastReceivedAt != nil {
		v := raw.LastReceivedAt.UTC().Format(time.RFC3339)
		f.LastReceivedAt = &v
		age := max(int64(now.Sub(*raw.LastReceivedAt).Seconds()), 0)
		f.AgeSeconds = &age
		f.State = FreshnessOK
		if now.Sub(*raw.LastReceivedAt) > DashTodayStaleAfter {
			f.State = FreshnessStale
		}
	}
	return f
}

// BuildDashTodayNetwork sums the authorized stores. Totals cover only stores
// with data (StoresWithData says how many); the comparison is null unless every
// store has both today and D-7 figures, so it never compares unlike sets.
func BuildDashTodayNetwork(stores []DashTodayStore) *DashTodayNetwork {
	n := &DashTodayNetwork{StoresTotal: len(stores), Hours: []DashTodayHour{}}
	var net, coupons, pNet, pCoupons big.Rat
	var haveNet, havePrev bool
	allCompare := len(stores) > 0
	hours := map[int]*DashTodayHour{}
	sums := map[int][2]*big.Rat{}
	for h := DashTodayFirstHour; h <= DashTodayLastHour; h++ {
		hours[h] = &DashTodayHour{Hour: h}
		sums[h] = [2]*big.Rat{}
	}
	for _, s := range stores {
		if s.Freshness.State == FreshnessStale {
			n.StoresStale++
		}
		if s.KPIs.Net != nil {
			n.StoresWithData++
			haveNet = true
			net.Add(&net, exact(*s.KPIs.Net))
			coupons.Add(&coupons, exact(*s.KPIs.Coupons))
		}
		if s.KPIs.PreviousNet != nil && s.KPIs.Net != nil {
			pNet.Add(&pNet, exact(*s.KPIs.PreviousNet))
			pCoupons.Add(&pCoupons, exact(*s.KPIs.PreviousCoupons))
			havePrev = true
		} else {
			allCompare = false
		}
		if s.KPIs.LastSaleAt != nil && (n.LastSale == nil || *s.KPIs.LastSaleAt > n.LastSale.At) {
			n.LastSale = &DashTodayLastSale{At: *s.KPIs.LastSaleAt, StoreID: s.ID, StoreName: s.Name}
		}
		for _, h := range s.Hours {
			hr := hours[h.Hour]
			hr.InProgress = hr.InProgress || h.InProgress
			p := sums[h.Hour]
			if h.Net != nil {
				if p[0] == nil {
					p[0] = new(big.Rat)
				}
				p[0].Add(p[0], exact(*h.Net))
			}
			if h.PreviousNet != nil {
				if p[1] == nil {
					p[1] = new(big.Rat)
				}
				p[1].Add(p[1], exact(*h.PreviousNet))
			}
			sums[h.Hour] = p
		}
	}
	for h := DashTodayFirstHour; h <= DashTodayLastHour; h++ {
		hr := hours[h]
		hr.Net = decimal(sums[h][0])
		if allCompare {
			hr.PreviousNet = decimal(sums[h][1])
		}
		n.Hours = append(n.Hours, *hr)
	}
	if haveNet {
		n.KPIs.Net = decimal(&net)
		cs := coupons.FloatString(0)
		n.KPIs.Coupons = &cs
		n.KPIs.Ticket = quotient(n.KPIs.Net, &cs, false)
	}
	if allCompare && havePrev {
		n.KPIs.PreviousNet = decimal(&pNet)
		pc := pCoupons.FloatString(0)
		n.KPIs.PreviousCoupons = &pc
		n.KPIs.PreviousTicket = quotient(n.KPIs.PreviousNet, &pc, false)
		n.KPIs.NetChange = pctChange(n.KPIs.Net, n.KPIs.PreviousNet)
		n.KPIs.CouponsChange = pctChange(n.KPIs.Coupons, n.KPIs.PreviousCoupons)
		n.KPIs.TicketChange = pctChange(n.KPIs.Ticket, n.KPIs.PreviousTicket)
	}
	if n.LastSale != nil {
		v := n.LastSale.At
		n.KPIs.LastSaleAt = &v
	}
	return n
}
