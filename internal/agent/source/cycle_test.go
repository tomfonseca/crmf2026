package source

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/go-sql-driver/mysql"
)

func sumStep(rows ...[]driver.Value) step {
	return step{needle: daySumSQL(), cols: []string{"hour", "count", "sum", "xor"}, rows: rows}
}

func cycleFixture(t *testing.T) *scripted {
	t.Helper()
	return incrementalFixture(t,
		step{needle: probeSQL, cols: []string{"max"}, rows: [][]driver.Value{{int64(500)}}},
		deltaStep(captureRows(1, 2)),
		sumStep([]driver.Value{int64(10), int64(2), "6000000000", "0"}, []driver.Value{int64(23), int64(1), "4000000000", "4000000000"}),
	)
}

func assertCycleSnapshot(t *testing.T, s *scripted) {
	t.Helper()
	if s.begins != 1 || s.rollbacks != 1 || s.at != len(s.steps) || len(s.execs) != 2 {
		t.Fatal("incomplete single-session read-only snapshot")
	}
}

func TestReadCycleSingleSession(t *testing.T) {
	s := cycleFixture(t)
	opens := 0
	got, e := readCycle(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", 0, 0, 10, func(c *mysql.Config) (*sql.DB, error) {
		opens++
		return use(s)(c)
	})
	if e != nil || opens != 1 || got.MaxID != 500 || got.Delta.MaxID != 2 || len(got.Delta.Rows) != 2 {
		t.Fatal("cycle did not share the connection", e)
	}
	want := DaySum{Day: "2026-04-01", Total: rawsales.Checksum{Count: 3, Sum: 10000000000, Xor: 4000000000}, Hours: []HourSum{
		{Hour: 10, Sum: rawsales.Checksum{Count: 2, Sum: 6000000000}},
		{Hour: 23, Sum: rawsales.Checksum{Count: 1, Sum: 4000000000, Xor: 4000000000}},
	}}
	if !reflect.DeepEqual(got.Today, want) {
		t.Fatal("hour/day aggregation changed or absent hours included")
	}
	args := s.args[12]
	if len(args) != 3 || args[0].Value != int64(4) || args[1].Value != "2026-04-01 00:00:00" || args[2].Value != "2026-04-02 00:00:00" {
		t.Fatal("not bounded by store local day")
	}
	assertCycleSnapshot(t, s)
}

func TestReadCycleEmptyDay(t *testing.T) {
	s := incrementalFixture(t, step{needle: probeSQL, cols: []string{"max"}, rows: [][]driver.Value{{nil}}}, deltaStep(nil), sumStep())
	got, e := readCycle(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", 0, 0, 1, use(s))
	if e != nil || !reflect.DeepEqual(got, Cycle{Today: DaySum{Day: "2026-04-01"}}) {
		t.Fatal("empty day is not zero-count", e)
	}
	assertCycleSnapshot(t, s)
}

func TestReadCycleDiscardsEveryFailure(t *testing.T) {
	// Every preflight, business and postflight query, including late errors.
	for at := 0; at < len(cycleFixture(t).steps); at++ {
		t.Run(string(rune('A'+at)), func(t *testing.T) {
			s := cycleFixture(t)
			s.steps[at].late = errors.New("SENSITIVE")
			if at != 11 && at != 12 {
				s.steps[at].rows = nil
			}
			got, e := readCycle(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", 0, 0, 10, use(s))
			if e != ErrCapture || !reflect.DeepEqual(got, Cycle{}) {
				t.Fatal("partial cycle or unsafe error escaped")
			}
		})
	}
	s := cycleFixture(t)
	s.rollback = errors.New("SENSITIVE")
	got, e := readCycle(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", 0, 0, 10, use(s))
	if e != ErrCapture || !reflect.DeepEqual(got, Cycle{}) {
		t.Fatal("uncertain rollback escaped")
	}
}

func TestDaySumsSharedSnapshotAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		s := incrementalFixture(t, sumStep([]driver.Value{int64(0), int64(1), "4294967295", "4294967295"}), sumStep())
		if fail {
			s.steps[11].late = errors.New("SENSITIVE")
		}
		got, e := readDaySums(t.Context(), config(), []byte("synthetic-password"), []string{"2026-03-31", "2026-03-30"}, use(s))
		if fail {
			if e != ErrCapture || got != nil {
				t.Fatal("partial multi-day result escaped")
			}
			continue
		}
		if e != nil || len(got) != 2 || got[0].Day != "2026-03-31" || got[0].Total.Count != 1 || got[1].Day != "2026-03-30" || got[1].Total != (rawsales.Checksum{}) || len(got[1].Hours) != 0 {
			t.Fatal("multi-day result", e)
		}
		assertCycleSnapshot(t, s)
	}
}

func TestDaySumRejectsMalformedAggregates(t *testing.T) {
	for _, row := range [][]driver.Value{
		{int64(-1), int64(1), "1", "1"}, {int64(24), int64(1), "1", "1"},
		{int64(1), int64(0), "0", "0"}, {int64(1), int64(-1), "1", "1"},
		{int64(1), int64(1), "18446744073709551616", "1"},
		{int64(1), int64(1), "1.5", "1"}, {int64(1), int64(1), nil, "1"},
		{int64(1), int64(1), "1", "4294967296"},
	} {
		s := incrementalFixture(t, sumStep(row))
		got, e := readDaySums(t.Context(), config(), []byte("synthetic-password"), []string{"2026-04-01"}, use(s))
		if e != ErrCapture || got != nil {
			t.Fatal("invalid aggregate accepted")
		}
	}
	for _, rows := range [][][]driver.Value{
		{{int64(2), int64(1), "1", "1"}, {int64(2), int64(1), "1", "1"}},
		{{int64(2), int64(1), "1", "1"}, {int64(1), int64(1), "1", "1"}},
		{{int64(1), int64(math.MaxInt64), "1", "1"}, {int64(2), int64(1), "1", "1"}},
		{{int64(1), int64(1), "18446744073709551615", "1"}, {int64(2), int64(1), "1", "1"}},
	} {
		s := incrementalFixture(t, sumStep(rows...))
		got, e := readDaySums(t.Context(), config(), []byte("synthetic-password"), []string{"2026-04-01"}, use(s))
		if e != ErrCapture || got != nil {
			t.Fatal("unordered/overflow aggregate accepted")
		}
	}
}

func TestCycleConfigBeforeOpening(t *testing.T) {
	open := func(*mysql.Config) (*sql.DB, error) { t.Fatal("invalid input opened source"); return nil, nil }
	for _, tc := range []struct {
		day            string
		after, overlap int64
		limit          int
	}{
		{"bad", 0, 0, 1}, {"2026-02-30", 0, 0, 1}, {"2018-11-04", 0, 0, 1},
		{"2026-04-01", -1, 0, 1}, {"2026-04-01", 0, -1, 1},
		{"2026-04-01", 0, 0, 0}, {"2026-04-01", 0, 0, spool.MaxRows + 1},
	} {
		if got, e := readCycle(t.Context(), config(), []byte("synthetic-password"), tc.day, tc.after, tc.overlap, tc.limit, open); e != ErrConfig || !reflect.DeepEqual(got, Cycle{}) {
			t.Fatal("invalid cycle config")
		}
	}
	if got, e := readDaySums(t.Context(), config(), []byte("synthetic-password"), []string{"2026-04-01", "bad"}, open); e != ErrConfig || got != nil {
		t.Fatal("days not all validated before opening")
	}
	if got, e := readDaySums(t.Context(), config(), []byte("synthetic-password"), nil, open); e != nil || got != nil {
		t.Fatal("empty days should do nothing")
	}
}
