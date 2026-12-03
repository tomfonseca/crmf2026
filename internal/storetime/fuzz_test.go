package storetime_test

import (
	"testing"
	"time"

	"github.com/crmf/crmf/internal/storetime"
)

func FuzzResolveNeverNormalizesOrReturnsPartialResults(f *testing.F) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		f.Fatal(e)
	}
	for _, s := range []string{"2026-04-30 23:59:59", "2000-02-29 00:00:00", "2018-11-04 00:30:00", "2018-02-17 23:30:00", "2100-12-31 23:59:59", "0000-00-00 00:00:00", "", "2026-04-01 12:00:00.1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got, e := p.Resolve(raw)
		if e != nil {
			if got != (storetime.Resolved{}) {
				t.Fatal("partial result on error")
			}
			if e != storetime.ErrDate && e != storetime.ErrNonexistent && e != storetime.ErrAmbiguous {
				t.Fatal("unexpected error class", e)
			}
			return
		}
		if len(raw) != 19 || got.Raw != raw || got.BusinessDate != raw[:10] || got.Timezone != "America/Sao_Paulo" || got.RulesSHA256 != storetime.RulesSHA256 || got.UTC.Location() != time.UTC || got.UTC.Nanosecond() != 0 {
			t.Fatal("source identity/date/provenance changed")
		}
		// Independent profile invariant: the pinned Sao Paulo rules have only -02/-03
		// within 2000..2100. Fixed offsets are used HERE as an oracle, never by parser.
		const layout = "2006-01-02 15:04:05"
		if got.UTC.Add(-2*time.Hour).Format(layout) != raw && got.UTC.Add(-3*time.Hour).Format(layout) != raw {
			t.Fatal("accepted instant cannot reproduce original civil fields")
		}
	})
}
