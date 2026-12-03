package storetime_test

import (
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/storetime"
)

func TestDoesNotGuessOrShiftNonexistentAndAmbiguousCivilTimes(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	for _, tt := range []struct {
		raw  string
		want error
	}{
		{"2018-11-04 00:00:00", storetime.ErrNonexistent},
		{"2018-11-04 00:30:00", storetime.ErrNonexistent},
		{"2018-11-04 00:59:59", storetime.ErrNonexistent},
		{"2018-02-17 23:00:00", storetime.ErrAmbiguous},
		{"2018-02-17 23:30:00", storetime.ErrAmbiguous},
		{"2018-02-17 23:59:59", storetime.ErrAmbiguous},
	} {
		t.Run(tt.raw, func(t *testing.T) {
			got, e := p.Resolve(tt.raw)
			if !errors.Is(e, tt.want) || got != (storetime.Resolved{}) {
				t.Fatal("must not silently choose/normalize", got, e)
			}
		})
	}
}

func TestHistoricalIANAOffsetsAndExactTransitionEdges(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	for _, tt := range []struct{ raw, utc string }{
		{"2000-01-01 00:00:00", "2000-01-01T02:00:00Z"},
		{"2018-01-01 12:00:00", "2018-01-01T14:00:00Z"},
		{"2018-02-17 22:59:59", "2018-02-18T00:59:59Z"},
		{"2018-02-18 00:00:00", "2018-02-18T03:00:00Z"},
		{"2018-11-03 23:59:59", "2018-11-04T02:59:59Z"},
		{"2018-11-04 01:00:00", "2018-11-04T03:00:00Z"},
		{"2024-02-29 12:34:56", "2024-02-29T15:34:56Z"},
		{"2026-01-01 00:00:00", "2026-01-01T03:00:00Z"},
		{"2026-04-01 12:00:00", "2026-04-01T15:00:00Z"},
		{"2026-05-01 00:00:00", "2026-05-01T03:00:00Z"},
		{"2100-12-31 23:59:59", "2101-01-01T02:59:59Z"},
	} {
		t.Run(tt.raw, func(t *testing.T) {
			got, e := p.Resolve(tt.raw)
			if e != nil || got.UTC.Format(time.RFC3339) != tt.utc || got.BusinessDate != tt.raw[:10] {
				t.Fatal("IANA literal UTC/date", got, e)
			}
		})
	}
}
