package storetime

import (
	"errors"
	"time"
)

const MaxWindowDays = 31 // Same inclusive civil-day ceiling as announcement v1.
var ErrWindow = errors.New("store civil window invalid")

// Window describes temporal bounds ONLY, not identity/admission/snapshot/coverage
// or a new wire contract. FromDate/ThroughDate are inclusive civil dates;
// FromLocal/UntilLocal and FromUTC/UntilUTC are HALF-OPEN query bounds.
// Source DATETIME(0) uses LOCAL strings, never the UTC values by substitution.
type Window struct {
	FromDate, ThroughDate string
	FromLocal, UntilLocal string
	FromUTC, UntilUTC     time.Time
	Days                  int
	Timezone, RulesSHA256 string
}

// ResolveWindow maps1..31inclusive civil dates to two unique local midnights.
// Next date is computed in the NEUTRAL Gregorian calendar, not by adding24h to
// an instant or normalizing a missing midnight in the store zone. DST gap/fold
// at EITHER endpoint is an error+ZERO; ambiguous interior row times still need
// Resolve and quarantine, not unconditional admission because bounds exist.
func (p *Parser) ResolveWindow(from, through string) (Window, error) {
	if p == nil || p.loc == nil {
		return Window{}, ErrZone
	}
	if len(from) != 10 || len(through) != 10 {
		return Window{}, ErrWindow
	}
	a, e := time.Parse("2006-01-02", from)
	if e != nil || a.Year() < 2000 || a.Year() > 2100 || a.Format("2006-01-02") != from {
		return Window{}, ErrWindow
	}
	b, e := time.Parse("2006-01-02", through)
	if e != nil || b.Year() < 2000 || b.Year() > 2100 || b.Format("2006-01-02") != through || b.Before(a) {
		return Window{}, ErrWindow
	}
	// These are neutral UTC civil tuples, so division here counts Gregorian dates,
	// NOT elapsed zoned days. Supported101years fit time.Duration without overflow.
	days := int(b.Sub(a)/(24*time.Hour)) + 1
	if days > MaxWindowDays {
		return Window{}, ErrWindow
	}
	until := b.AddDate(0, 0, 1)
	lo, e := p.resolveWall(a.Format(layout), a)
	if e != nil {
		return Window{}, e
	}
	hi, e := p.resolveWall(until.Format(layout), until)
	if e != nil {
		return Window{}, e
	}
	if !hi.UTC.After(lo.UTC) {
		return Window{}, ErrZone
	}
	return Window{FromDate: from, ThroughDate: through, FromLocal: lo.Raw, UntilLocal: hi.Raw, FromUTC: lo.UTC, UntilUTC: hi.UTC, Days: days, Timezone: p.loc.String(), RulesSHA256: RulesSHA256}, nil
}
