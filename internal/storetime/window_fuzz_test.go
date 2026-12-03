package storetime_test

import (
	"github.com/crmf/crmf/internal/storetime"
	"testing"
	"time"
)

func FuzzWindowCivilBoundsAndNoPartialResults(f *testing.F) {
	f.Add(uint32(9600), uint8(30))
	f.Add(uint32(6882), uint8(1))
	f.Add(uint32(36889), uint8(1))
	p := windowParser(f)
	base := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	total := uint32(time.Date(2101, 1, 1, 0, 0, 0, 0, time.UTC).Sub(base) / (24 * time.Hour))
	f.Fuzz(func(t *testing.T, ordinal uint32, count uint8) {
		a := base.AddDate(0, 0, int(ordinal%total))
		days := int(count % 34)
		b := a.AddDate(0, 0, days-1)
		from, through := a.Format("2006-01-02"), b.Format("2006-01-02")
		got, e := p.ResolveWindow(from, through)
		if e != nil {
			if got != (storetime.Window{}) {
				t.Fatal("partial window on failure")
			}
			if days >= 1 && days <= 31 && b.Year() <= 2100 && e != storetime.ErrNonexistent && e != storetime.ErrAmbiguous {
				t.Fatal("valid civil range unexpected error", e)
			}
			return
		}
		if days < 1 || days > 31 || b.Year() > 2100 || got.Days != days || got.FromDate != from || got.ThroughDate != through || got.FromLocal != from+" 00:00:00" || got.UntilLocal != b.AddDate(0, 0, 1).Format("2006-01-02")+" 00:00:00" || got.Timezone != "America/Sao_Paulo" || got.RulesSHA256 != storetime.RulesSHA256 || !got.UntilUTC.After(got.FromUTC) {
			t.Fatal("civil bounds or rules changed")
		}
		start, e := p.Resolve(got.FromLocal)
		if e != nil || start.UTC != got.FromUTC {
			t.Fatal("window/row resolver disagree at start", e)
		}
		if b.Year() < 2100 || through != "2100-12-31" {
			end, e := p.Resolve(got.UntilLocal)
			if e != nil || end.UTC != got.UntilUTC {
				t.Fatal("window/row resolver disagree at exclusive end", e)
			}
		}
	})
}
