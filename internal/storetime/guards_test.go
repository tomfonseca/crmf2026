package storetime_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/storetime"
)

func TestInvalidOrUnsupportedDatesReturnZeroWithoutNormalization(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{"", "0000-00-00 00:00:00", "2026-00-01 12:00:00", "2026-01-00 12:00:00", "2026-02-29 12:00:00", "2100-02-29 00:00:00", "2026-04-31 12:00:00", "2026-13-01 12:00:00", "2026-04-01 24:00:00", "2026-04-01 12:60:00", "2026-04-01 12:00:60", "2026-4-01 12:00:00", "2026-04-01T12:00:00", "2026-04-01 12:00:00Z", "2026-04-01 12:00:00.0", "2026-04-01 12:00:00+03:00", "1999-12-31 23:59:59", "2101-01-01 00:00:00", " 2026-04-01 12:00:00", "2026-04-01 12:00:00\n", "2026-04-01 12:00:0\x00", strings.Repeat("x", 10000)} {
		got, e := p.Resolve(raw)
		if !errors.Is(e, storetime.ErrDate) || got != (storetime.Resolved{}) {
			t.Fatal("invalid/unsupported profile became normalized value", got, e)
		}
	}
}

func TestExplicitZoneHasNoDefaultOrAliasAndZeroParserRefuses(t *testing.T) {
	for _, z := range []string{"", "Local", "UTC", "Brazil/East", "America/New_York", "America/Sao_paulo", " America/Sao_Paulo", "../America/Sao_Paulo", "-03:00"} {
		p, e := storetime.New(z)
		if p != nil || e != storetime.ErrZone {
			t.Fatal("unapproved zone became default/alias", e)
		}
	}
	for _, p := range []*storetime.Parser{nil, new(storetime.Parser)} {
		got, e := p.Resolve("2026-04-01 12:00:00")
		if e != storetime.ErrZone || got != (storetime.Resolved{}) {
			t.Fatal("zero parser accepted datetime", got, e)
		}
	}
}

func TestPinnedRulesIgnoreMachineTimezoneAndZoneinfo(t *testing.T) {
	// Nonsecret test-only environment. No OS clock or installation changes.
	t.Setenv("ZONEINFO", t.TempDir()+"/deliberately-missing-zoneinfo")
	t.Setenv("TZ", "Pacific/Kiritimati")
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	got, e := p.Resolve("2018-01-01 12:00:00")
	if e != nil || got.UTC.Hour() != 14 {
		t.Fatal("environment replaced pinned historical rules", got, e)
	}
	got, e = p.Resolve("2018-11-04 00:30:00")
	if e != storetime.ErrNonexistent || got != (storetime.Resolved{}) {
		t.Fatal("environment changed gap policy", got, e)
	}
}

func TestParserCanBeSharedWithoutMutablePerRowState(t *testing.T) {
	p, e := storetime.New("America/Sao_Paulo")
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				got, e := p.Resolve("2026-04-30 23:59:59")
				if e != nil || got.BusinessDate != "2026-04-30" || got.UTC.Hour() != 2 {
					t.Error("shared parser result changed", e)
					return
				}
			}
		})
	}
	wg.Wait()
}
