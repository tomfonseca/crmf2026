package storetime_test

import (
	"github.com/crmf/crmf/internal/storetime"
	"testing"
	"time"
)

func TestInclusiveAprilWindowUsesExclusiveLocalMayBoundWithoutAdmittingMay(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.ResolveWindow("2026-04-01", "2026-04-30")
	if e != nil || got.FromDate != "2026-04-01" || got.ThroughDate != "2026-04-30" || got.Days != 30 || got.FromLocal != "2026-04-01 00:00:00" || got.UntilLocal != "2026-05-01 00:00:00" || got.FromUTC.Format(time.RFC3339) != "2026-04-01T03:00:00Z" || got.UntilUTC.Format(time.RFC3339) != "2026-05-01T03:00:00Z" || got.RulesSHA256 != storetime.RulesSHA256 || got.Timezone != "America/Sao_Paulo" {
		t.Fatal("civil inclusive window/exclusive source bounds/provenance", got, e)
	}
}
