package storetime_test

import (
	"github.com/crmf/crmf/internal/storetime"
	"testing"
	"time"
)

func windowParser(t testing.TB) *storetime.Parser {
	t.Helper()
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestWindowCalendarDaysAreNotAlways24Hours(t *testing.T) {
	p := windowParser(t)
	for _, tt := range []struct {
		from, through, lo, hi string
		days, hours           int
	}{
		{"2018-02-17", "2018-02-17", "2018-02-17T02:00:00Z", "2018-02-18T03:00:00Z", 1, 25},
		{"2018-11-03", "2018-11-04", "2018-11-03T03:00:00Z", "2018-11-05T02:00:00Z", 2, 47},
		{"2024-02-28", "2024-03-01", "2024-02-28T03:00:00Z", "2024-03-02T03:00:00Z", 3, 72},
		{"2026-01-01", "2026-01-31", "2026-01-01T03:00:00Z", "2026-02-01T03:00:00Z", 31, 744},
		{"2000-01-01", "2000-01-01", "2000-01-01T02:00:00Z", "2000-01-02T02:00:00Z", 1, 24},
		{"2100-12-31", "2100-12-31", "2100-12-31T03:00:00Z", "2101-01-01T03:00:00Z", 1, 24},
	} {
		t.Run(tt.from, func(t *testing.T) {
			got, e := p.ResolveWindow(tt.from, tt.through)
			if e != nil || got.Days != tt.days || got.FromUTC.Format(time.RFC3339) != tt.lo || got.UntilUTC.Format(time.RFC3339) != tt.hi || got.UntilUTC.Sub(got.FromUTC) != time.Duration(tt.hours)*time.Hour {
				t.Fatal("calendar/UTC literal boundaries", got, e)
			}
		})
	}
	// Interior fold remains ambiguous even when window endpoints are unique.
	if _, e := p.Resolve("2018-02-17 23:30:00"); e != storetime.ErrAmbiguous {
		t.Fatal("window must not choose a fold occurrence", e)
	}
	// Exclusive2101 boundary must NOT broaden the public point-value profile.
	if _, e := p.Resolve("2101-01-01 00:00:00"); e != storetime.ErrDate {
		t.Fatal("exclusive boundary widened row profile", e)
	}
}
func TestWindowRejectsMissingMidnightAtEitherEndpointWithoutShifting(t *testing.T) {
	p := windowParser(t)
	for _, tt := range [][2]string{{"2018-11-04", "2018-11-04"}, {"2018-11-03", "2018-11-03"}} {
		got, e := p.ResolveWindow(tt[0], tt[1])
		if e != storetime.ErrNonexistent || got != (storetime.Window{}) {
			t.Fatal("missing midnight shifted or partial", got, e)
		}
	}
}
func TestWindowDateProfileBoundsAndZeroParser(t *testing.T) {
	p := windowParser(t)
	for _, tt := range [][2]string{{"", "2026-04-01"}, {"2026-04-01", ""}, {"2026-4-01", "2026-04-01"}, {"2026-04-01 ", "2026-04-01"}, {"0000-00-00", "2026-04-01"}, {"1999-12-31", "2000-01-01"}, {"2100-12-31", "2101-01-01"}, {"2026-02-29", "2026-03-01"}, {"2100-02-29", "2100-03-01"}, {"2026-04-02", "2026-04-01"}, {"2026-01-01", "2026-02-01"}, {"2000-01-01", "2100-12-31"}} {
		got, e := p.ResolveWindow(tt[0], tt[1])
		if e != storetime.ErrWindow || got != (storetime.Window{}) {
			t.Fatal("bad range normalized/admitted/partial", got, e)
		}
	}
	for _, zero := range []*storetime.Parser{nil, new(storetime.Parser)} {
		got, e := zero.ResolveWindow("2026-04-01", "2026-04-01")
		if e != storetime.ErrZone || got != (storetime.Window{}) {
			t.Fatal("zero parser fallback", e)
		}
	}
}
