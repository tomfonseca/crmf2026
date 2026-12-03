package source

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/go-sql-driver/mysql"
)

func hoursStep(rows [][]driver.Value) step {
	return step{needle: hoursSQL(2), cols: projection(), rows: rows}
}

func TestReadHoursBoundsLookaheadAndMax(t *testing.T) {
	for _, limit := range []int{1, 2, 200, spool.MaxRows} {
		for _, extra := range []int{-1, 0, 1} {
			rows := captureRows(1, limit+extra)
			// IDs need not increase across different hours.
			if len(rows) > 1 {
				rows[0][1] = "99999"
				for i := 1; i < len(rows); i++ {
					rows[i][3] = "2026-04-01 11:00:00"
				}
			}
			s := incrementalFixture(t, hoursStep(rows))
			got, e := readHours(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", []int{11, 10, 11}, limit, use(s))
			if e != nil || len(got.Rows) != min(limit, len(rows)) || got.Truncated != (extra == 1) {
				t.Fatal("wrong hour limit/lookahead", e)
			}
			if len(rows) > 1 && got.MaxID != 99999 {
				t.Fatal("MaxID was last ID rather than highest retained ID")
			}
			args := s.args[10]
			want := []any{int64(4), "2026-04-01 00:00:00", "2026-04-02 00:00:00", int64(10), int64(11), int64(limit + 1)}
			for i := range want {
				if args[i].Value != want[i] {
					t.Fatal("unbound or unnormalized hours")
				}
			}
			assertCycleSnapshot(t, s)
		}
	}
}

func TestReadHoursRejectsBadRowsAndFailures(t *testing.T) {
	for _, kind := range []string{"duplicate", "descending", "wrong_store", "null_id", "id_format", "zero_id", "null_time", "bad_time", "outside_day", "unrequested_hour", "late", "projection", "too_many", "rollback", "catalog", "lookahead"} {
		t.Run(kind, func(t *testing.T) {
			s := incrementalFixture(t, hoursStep(captureRows(1, 2)))
			r := s.steps[10].rows[1]
			switch kind {
			case "duplicate":
				r[1] = "1"
			case "descending":
				s.steps[10].rows[0][3] = "2026-04-01 11:00:00"
			case "wrong_store":
				r[0] = "7"
			case "null_id":
				r[1] = nil
			case "id_format":
				r[1] = "02"
			case "zero_id":
				r[1] = "0"
			case "null_time":
				r[3] = nil
			case "bad_time":
				r[3] = "2026-02-30 10:00:00"
			case "outside_day":
				r[3] = "2026-04-02 10:00:00"
			case "unrequested_hour":
				r[3] = "2026-04-01 12:00:00"
			case "late":
				s.steps[10].late = errors.New("SENSITIVE")
			case "projection":
				s.steps[10].cols = []string{"wrong"}
			case "too_many":
				s.steps[10].rows = captureRows(1, 3)
			case "rollback":
				s.rollback = errors.New("SENSITIVE")
			case "catalog":
				s.steps[11].rows[0][1] = "bigint(20)"
			case "lookahead":
				r[0] = "7"
			}
			got, e := readHours(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", []int{10, 11}, 1, use(s))
			if e != ErrCapture || !reflect.DeepEqual(got, Delta{}) {
				t.Fatal("partial hour rows or unsafe error escaped")
			}
		})
	}
}

func TestReadHoursConfigAndEmpty(t *testing.T) {
	open := func(*mysql.Config) (*sql.DB, error) { t.Fatal("invalid/empty hours opened source"); return nil, nil }
	for _, tc := range []struct {
		day   string
		hours []int
		limit int
	}{
		{"bad", []int{1}, 1}, {"2018-11-04", []int{1}, 1},
		{"2026-04-01", []int{-1}, 1}, {"2026-04-01", []int{24}, 1},
		{"2026-04-01", []int{1}, 0}, {"2026-04-01", []int{1}, spool.MaxRows + 1},
	} {
		if got, e := readHours(t.Context(), config(), []byte("synthetic-password"), tc.day, tc.hours, tc.limit, open); e != ErrConfig || !reflect.DeepEqual(got, Delta{}) {
			t.Fatal("invalid hours config")
		}
	}
	if got, e := readHours(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", nil, 1, open); e != nil || !reflect.DeepEqual(got, Delta{}) {
		t.Fatal("empty hours not a no-op")
	}
	s := incrementalFixture(t, hoursStep(nil))
	got, e := readHours(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", []int{10, 11}, 1, use(s))
	if e != nil || !reflect.DeepEqual(got, Delta{}) {
		t.Fatal("absent hours", e)
	}
	assertCycleSnapshot(t, s)
}
