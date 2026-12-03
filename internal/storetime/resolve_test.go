package storetime_test

import (
	"testing"
	"time"

	"github.com/crmf/crmf/internal/storetime"
)

func TestPreservesLocalAprilDateWhileUTCIsMay(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.Resolve("2026-04-30 23:59:59")
	if e != nil || got.Raw != "2026-04-30 23:59:59" || got.BusinessDate != "2026-04-30" || got.Timezone != "America/Sao_Paulo" || got.UTC.Format(time.RFC3339) != "2026-05-01T02:59:59Z" || got.UTC.Location() != time.UTC || got.RulesSHA256 != storetime.RulesSHA256 {
		t.Fatal("local date/UTC/provenance", got, e)
	}
}
