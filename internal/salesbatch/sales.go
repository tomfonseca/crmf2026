// Package salesbatch validates and summarizes already-mapped sales for ONE store.
// It does not interpret ERP columns, authorize devices, prove coverage, or load DBs.
package salesbatch

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxItems = 5000                   // Processing chunk, not a full-day/batch coverage guarantee.
const maxDecimal int64 = 99999999999999 // numeric(14,4), scaled by 10000.
var ErrInvalid = errors.New("canonical sales chunk invalid")
var decimalPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,9})(\.[0-9]{1,4})?$`)

// Source civil dates are 2000..2100, not UTC years. Allow a bounded +/-24h
// instant envelope at the outer civil-date edges. This is only a syntax/domain
// guard, NOT proof of the row's store timezone/business-date correspondence.
var minimumSoldAt = time.Date(1999, time.December, 31, 0, 0, 0, 0, time.UTC)
var maximumSoldAtExclusive = time.Date(2101, time.January, 2, 0, 0, 0, 0, time.UTC)

// Item is mapper output, NOT the device upload format (which remains Parquet).
// There is deliberately no tenant/store selector, cost, target, or personal data.
// RowKey/SaleKey are opaque; no correspondence to ERP columns is assumed.
// Seller/Group may be unknown. Group is a leaf; ancestors are never synthesized.
type Item struct {
	RowKey, SaleKey, ProductID     string
	Seller, Group                  *string
	Day, SoldAt                    string
	Quantity, Gross, Discount, Net string
	Status                         string
}

type Totals struct {
	Gross, Discount, Net, Quantity string
	// Costs remain NULL/unvalidated until the source mapping is approved.
	Cost       *string
	CostStatus string
}
type StoreDay struct {
	Day string
	Totals
	Coupons    int64
	LastSaleAt time.Time
}
type SellerDay struct {
	Day    string
	Seller *string
	Totals
	Coupons int64
}

// GroupDay has NO coupon column: coupons are not additive across groups.
type GroupDay struct {
	Day           string
	Seller, Group *string
	Net, Quantity string
	Cost          *string
	CostStatus    string
}
type Summary struct {
	InputRows, SoldRows int
	Stores              []StoreDay
	Sellers             []SellerDay
	Groups              []GroupDay
}
type grain struct{ day, seller, group string }
type accumulator struct {
	quantity, gross, discount, net int64
	coupons                        map[string]struct{}
	last                           time.Time
}
type parsed struct {
	quantity, gross, discount, net int64
	sold                           time.Time
}

func key(s string, limit int) bool {
	if !utf8.ValidString(s) || len(s) == 0 || len(s) > limit*4 || utf8.RuneCountInString(s) > limit {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return strings.TrimSpace(s) != ""
}
func optionalKey(s *string, limit int) bool { return s == nil || key(*s, limit) }
func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func decimal(s string) (int64, bool) {
	if len(s) > 16 || !decimalPattern.MatchString(s) {
		return 0, false
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, fraction, _ := strings.Cut(s, ".")
	fraction += strings.Repeat("0", 4-len(fraction))
	n, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil || n > maxDecimal {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}
func format(n int64) (string, error) {
	if n > maxDecimal || n < -maxDecimal {
		return "", ErrInvalid
	}
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	return fmt.Sprintf("%s%d.%04d", sign, n/10000, n%10000), nil
}
func parse(row Item) (parsed, error) {
	var p parsed
	if !key(row.RowKey, 256) || !key(row.SaleKey, 256) || !key(row.ProductID, 128) || !optionalKey(row.Seller, 64) || !optionalKey(row.Group, 128) {
		return p, ErrInvalid
	}
	day, err := time.Parse("2006-01-02", row.Day)
	if err != nil || len(row.Day) != 10 || day.Year() < 2000 || day.Year() > 2100 {
		return p, ErrInvalid
	}
	// Business date is independently mapped. Do not assume ERP midnight/closing rules.
	p.sold, err = time.Parse(time.RFC3339Nano, row.SoldAt)
	if err != nil || len(row.SoldAt) > 35 || p.sold.Before(minimumSoldAt) || !p.sold.Before(maximumSoldAtExclusive) {
		return p, ErrInvalid
	}
	if row.Status != "sold" && row.Status != "cancelled" && row.Status != "returned" {
		return p, ErrInvalid
	}
	var ok bool
	if p.quantity, ok = decimal(row.Quantity); !ok {
		return p, ErrInvalid
	}
	if p.gross, ok = decimal(row.Gross); !ok {
		return p, ErrInvalid
	}
	if p.discount, ok = decimal(row.Discount); !ok {
		return p, ErrInvalid
	}
	if p.net, ok = decimal(row.Net); !ok || p.net != p.gross-p.discount {
		return p, ErrInvalid
	}
	return p, nil
}
func add(m map[grain]*accumulator, k grain, row Item, p parsed) {
	a := m[k]
	if a == nil {
		a = &accumulator{coupons: make(map[string]struct{})}
		m[k] = a
	}
	// Bounded 5000 * numeric(14,4) fits int64, even if final SQL numeric would overflow.
	a.quantity += p.quantity
	a.gross += p.gross
	a.discount += p.discount
	a.net += p.net
	a.coupons[row.SaleKey] = struct{}{}
	if p.sold.After(a.last) {
		a.last = p.sold.UTC()
	}
}
func totals(a *accumulator) (Totals, error) {
	var t Totals
	var err error
	if t.Quantity, err = format(a.quantity); err != nil {
		return t, err
	}
	if t.Gross, err = format(a.gross); err != nil {
		return t, err
	}
	if t.Discount, err = format(a.discount); err != nil {
		return t, err
	}
	if t.Net, err = format(a.net); err != nil {
		return t, err
	}
	t.CostStatus = "unvalidated"
	return t, nil
}
func ordered(m map[grain]*accumulator) []grain {
	keys := make([]grain, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.day != b.day {
			return a.day < b.day
		}
		if a.seller != b.seller {
			return a.seller < b.seller
		}
		return a.group < b.group
	})
	return keys
}

// Summarize returns deterministic, exact CHUNK aggregates. Never sum its coupon
// counts across chunks to produce daily totals; the loader must deduplicate over
// all daily facts. Empty input does not establish coverage or a known zero day.
// Returned/cancelled rows remain valid canonical records but do not count as sold.
// The mapper, not this module, decides how ERP statuses map to canonical statuses.
func Summarize(rows []Item) (Summary, error) {
	zero := Summary{}
	if len(rows) > MaxItems {
		return zero, ErrInvalid
	}
	result := Summary{InputRows: len(rows), Stores: []StoreDay{}, Sellers: []SellerDay{}, Groups: []GroupDay{}}
	seen := make(map[string]struct{}, len(rows))
	stores := make(map[grain]*accumulator)
	sellers := make(map[grain]*accumulator)
	groups := make(map[grain]*accumulator)
	for _, row := range rows {
		p, err := parse(row)
		if err != nil {
			return zero, err
		}
		if _, exists := seen[row.RowKey]; exists {
			return zero, ErrInvalid
		}
		seen[row.RowKey] = struct{}{}
		if row.Status != "sold" {
			continue
		}
		result.SoldRows++
		add(stores, grain{day: row.Day}, row, p)
		add(sellers, grain{day: row.Day, seller: value(row.Seller)}, row, p)
		add(groups, grain{day: row.Day, seller: value(row.Seller), group: value(row.Group)}, row, p)
	}
	for _, k := range ordered(stores) {
		a := stores[k]
		t, err := totals(a)
		if err != nil {
			return zero, err
		}
		result.Stores = append(result.Stores, StoreDay{k.day, t, int64(len(a.coupons)), a.last})
	}
	for _, k := range ordered(sellers) {
		a := sellers[k]
		t, err := totals(a)
		if err != nil {
			return zero, err
		}
		result.Sellers = append(result.Sellers, SellerDay{k.day, optional(k.seller), t, int64(len(a.coupons))})
	}
	for _, k := range ordered(groups) {
		a := groups[k]
		net, err := format(a.net)
		if err != nil {
			return zero, err
		}
		quantity, err := format(a.quantity)
		if err != nil {
			return zero, err
		}
		result.Groups = append(result.Groups, GroupDay{k.day, optional(k.seller), optional(k.group), net, quantity, nil, "unvalidated"})
	}
	return result, nil
}
