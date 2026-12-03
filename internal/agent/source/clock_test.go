package source

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/storetime"
	"github.com/go-sql-driver/mysql"
)

func TestClockReferencePinnedZoneNoHostDateFallback(t *testing.T) {
	t.Setenv("TZ", "Pacific/Auckland")
	t.Setenv("ZONEINFO", "unavailable-test-only")
	for _, sample := range [][2]string{
		{"2026-01-01 23:59:59.123456", "2026-01-02 02:59:59.123456"},
		{"2099-12-31 00:00:00.000001", "2099-12-31 03:00:00.000001"},
		{"2018-12-01 12:00:00.999999", "2018-12-01 14:00:00.999999"},
	} {
		got, e := resolveClock("America/Sao_Paulo", sample[0], sample[1])
		if e != nil || got.LocalDate != sample[0][:10] || got.LocalTime != sample[0] || got.RulesSHA256 != storetime.RulesSHA256 || !got.ReadOnly || got.BusinessRowsRead != 0 || got.CaptureAuthorized {
			t.Fatal("invalid reference/host-derived date", got, e)
		}
	}
	for _, sample := range [][2]string{
		{"2026-01-01 23:59:59.123456", "2026-01-02 02:59:59.123455"}, // microsecond mismatch
		{"2026-01-01 12:00:00.000000", "2026-01-01 12:00:00.000000"}, // UTC session is NOT store local
		{"2026-01-01 12:00:00.000000", "2026-01-01 14:00:00.000000"}, // fixed -02 currently wrong
		{"2018-11-04 00:30:00.000000", "2018-11-04 03:30:00.000000"}, // gap
		{"2019-02-16 23:30:00.000000", "2019-02-17 01:30:00.000000"}, // fold despite UTC evidence
		{"0000-00-00 00:00:00.000000", "2026-01-01 00:00:00.000000"},
		{"2101-01-01 00:00:00.000000", "2101-01-01 03:00:00.000000"},
		{"2026-01-01 12:00:00", "2026-01-01 15:00:00.000000"},
	} {
		if got, e := resolveClock("America/Sao_Paulo", sample[0], sample[1]); e != ErrClock || got != (ClockObservation{}) {
			t.Fatal("uncertain reference accepted or partial result", got, e)
		}
	}
	if got, e := resolveClock("UTC", "2026-01-01 12:00:00.000000", "2026-01-01 12:00:00.000000"); e != ErrClock || got != (ClockObservation{}) {
		t.Fatal("unapproved zone")
	}
}
func clockFixture(t *testing.T) *scripted {
	t.Helper()
	s := fixture(t)
	s.steps = append(s.steps, step{needle: "DATE_FORMAT(NOW(6)", cols: []string{"source_now", "source_utc"}, rows: [][]driver.Value{{"2026-01-01 23:59:59.123456", "2026-01-02 02:59:59.123456"}}})
	return s
}
func TestClockOnlyAfterOriginalReadonlyPreflightAndPositiveRollback(t *testing.T) {
	s := clockFixture(t)
	got, e := probeClock(t.Context(), config(), []byte("synthetic-password"), use(s))
	if e != nil || got.LocalDate != "2026-01-01" || s.begins != 1 || s.rollbacks != 1 || s.at != len(s.steps) || s.queries[len(s.queries)-1] != clockQuery || len(s.execs) != 2 {
		t.Fatal("clock read outside original bounded transaction", got, e)
	}
	for _, mode := range []string{"wrong-zone", "null", "extra-row", "late-error", "rollback", "preflight"} {
		t.Run(mode, func(t *testing.T) {
			s := clockFixture(t)
			last := len(s.steps) - 1
			switch mode {
			case "wrong-zone":
				s.steps[last].rows[0][1] = s.steps[last].rows[0][0]
			case "null":
				s.steps[last].rows[0][0] = nil
			case "extra-row":
				s.steps[last].rows = append(s.steps[last].rows, s.steps[last].rows[0])
			case "late-error":
				s.steps[last].late = errors.New("SENSITIVE")
			case "rollback":
				s.rollback = errors.New("SENSITIVE")
			case "preflight":
				s.steps[0].rows[0][1] = "0"
			}
			got, e := probeClock(t.Context(), config(), []byte("synthetic-password"), use(s))
			if e == nil || got != (ClockObservation{}) {
				t.Fatal("failed clock returned partial sample")
			}
			if mode == "preflight" && s.at == len(s.steps) {
				t.Fatal("clock read before readonly preflight")
			}
		})
	}
}
func TestInvalidClockCredentialNeverOpensSource(t *testing.T) {
	got, e := probeClock(t.Context(), config(), nil, func(*mysql.Config) (*sql.DB, error) { t.Fatal("invalid credential reached source"); return nil, nil })
	if e != ErrConfig || got != (ClockObservation{}) {
		t.Fatal("invalid credential accepted")
	}
}
