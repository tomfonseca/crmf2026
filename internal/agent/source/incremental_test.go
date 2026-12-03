package source

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/go-sql-driver/mysql"
)

func incrementalFixture(t *testing.T, steps ...step) *scripted {
	t.Helper()
	s := fixture(t)
	s.business = true
	s.steps = append(s.steps, steps...)
	s.steps = append(s.steps, fixture(t).steps[6:10]...)
	return s
}

func deltaStep(rows [][]driver.Value) step {
	return step{needle: deltaSQL(), cols: projection(), rows: rows}
}

func assertIncrementalSnapshot(t *testing.T, s *scripted) {
	t.Helper()
	if s.begins != 1 || s.rollbacks != 1 || s.at != len(s.steps) || len(s.execs) != 2 {
		t.Fatal("incomplete read-only snapshot")
	}
	for _, q := range s.queries {
		if strings.Contains(q, "FROM gerente.movment") && (!strings.Contains(q, "FORCE INDEX (PRIMARY)") || strings.Contains(q, "OFFSET")) {
			t.Fatal("unsafe incremental SQL")
		}
	}
}

func TestIncrementalDeltaBoundsAndOverlap(t *testing.T) {
	for _, tc := range []struct {
		name           string
		after, overlap int64
		first, n       int
	}{
		{"empty", 500, 10, 491, 0},
		{"overlap_redelivers", 100, 10, 91, 20},
		{"from_zero", 0, 0, 1, 3},
		{"overlap_above_after", 3, math.MaxInt64, 1, 3},
		{"int64_boundary", math.MaxInt64, math.MaxInt64, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := incrementalFixture(t, deltaStep(captureRows(tc.first, tc.n)))
			delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), tc.after, tc.overlap, 100, use(s))
			if e != nil || len(delta.Rows) != tc.n || delta.Truncated {
				t.Fatal("delta count/truncation", e)
			}
			wantMax := int64(0)
			if tc.n > 0 {
				wantMax = int64(tc.first + tc.n - 1)
			}
			if delta.MaxID != wantMax {
				t.Fatal("wrong retained maximum")
			}
			for i, r := range delta.Rows {
				if *r.Movement != strconv.Itoa(tc.first+i) || r.Net != nil || r.Deleted != nil || *r.Operation != "8" || *r.BasePrice != "12.30" || *r.Product != "-3" {
					t.Fatal("raw values/nulls changed")
				}
			}
			cursor := int64(0)
			if tc.after > tc.overlap {
				cursor = tc.after - tc.overlap
			}
			args := s.args[10]
			if len(args) != 3 || args[0].Value != int64(4) || args[1].Value != cursor || args[2].Value != int64(100) {
				t.Fatal("wrong ID overlap or binding")
			}
			assertIncrementalSnapshot(t, s)
		})
	}
}

func TestIncrementalDeltaLimitPagination(t *testing.T) {
	for _, limit := range []int{1, 199, 200, 201, spool.MaxRows} {
		for _, extra := range []int{-1, 0, 1} {
			t.Run(strconv.Itoa(limit)+"/"+strconv.Itoa(extra), func(t *testing.T) {
				n := limit + extra
				steps := []step{}
				cursors := []int64{}
				pageSizes := []int64{}
				for total := 0; ; {
					pageLimit := min(200, limit-total)
					if pageLimit == 0 {
						pageLimit = 1
					}
					count := min(pageLimit, n-total)
					steps = append(steps, deltaStep(captureRows(total+1, count)))
					cursors = append(cursors, int64(total))
					pageSizes = append(pageSizes, int64(pageLimit))
					total += count
					if count < pageLimit || total > limit {
						break
					}
				}
				s := incrementalFixture(t, steps...)
				delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), 0, 0, limit, use(s))
				want := min(n, limit)
				if e != nil || len(delta.Rows) != want || delta.MaxID != int64(want) || delta.Truncated != (extra == 1) {
					t.Fatal("limit/lookahead result", e)
				}
				for i := range steps {
					a := s.args[10+i]
					if len(a) != 3 || a[0].Value != int64(4) || a[1].Value != cursors[i] || a[2].Value != pageSizes[i] {
						t.Fatal("pagination not bound to last ID or 200-row pages")
					}
				}
				assertIncrementalSnapshot(t, s)
			})
		}
	}
}

func TestIncrementalDeltaGapsAndLargeIDs(t *testing.T) {
	rows := captureRows(1, 3)
	ids := []string{"2154000001", "2154000100", "2154000999"}
	for i := range rows {
		rows[i][1] = ids[i]
	}
	s := incrementalFixture(t, deltaStep(rows))
	delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), 2154001000, 1000, 10, use(s))
	if e != nil || delta.MaxID != 2154000999 || len(delta.Rows) != 3 || delta.Truncated {
		t.Fatal("ID overlap treated as row count or 32-bit ID", e)
	}
	for i := range ids {
		if *delta.Rows[i].Movement != ids[i] {
			t.Fatal("gapped ID changed")
		}
	}
	assertIncrementalSnapshot(t, s)
}

func TestIncrementalDeltaRejectsInvalidRowsAndUncertainReads(t *testing.T) {
	for _, kind := range []string{"duplicate", "descending", "below_cursor", "noncanonical", "overflow", "null_id", "wrong_store", "null_store", "null_time", "short_time", "invalid_time", "projection", "late_error", "too_many", "rollback", "catalog_race", "index_race", "engine_race", "lookahead"} {
		t.Run(kind, func(t *testing.T) {
			s := incrementalFixture(t, deltaStep(captureRows(1, 200)), deltaStep(captureRows(201, 1)))
			r := s.steps[11].rows[0]
			switch kind {
			case "duplicate":
				r[1] = "200"
			case "descending":
				r[1] = "199"
			case "below_cursor":
				s.steps[10].rows[0][1] = "0"
			case "noncanonical":
				r[1] = "0201"
			case "overflow":
				r[1] = "9223372036854775808"
			case "null_id":
				r[1] = nil
			case "wrong_store":
				r[0] = "7"
			case "null_store":
				r[0] = nil
			case "null_time":
				r[3] = nil
			case "short_time":
				r[3] = "2026-04-01 1:00:00"
			case "invalid_time":
				r[3] = "2026-02-30 10:00:00"
			case "projection":
				s.steps[11].cols = []string{"wrong"}
			case "late_error":
				s.steps[11].late = errors.New("SENSITIVE")
			case "too_many":
				s.steps[11].rows = captureRows(201, 2)
			case "rollback":
				s.rollback = errors.New("SENSITIVE")
			case "catalog_race":
				s.steps[12].rows[0][1] = "bigint(20)"
			case "index_race":
				s.steps[14].rows[1][0] = "valor_tot"
			case "engine_race":
				s.steps[15].rows[0][0] = "MyISAM"
			case "lookahead":
				r[3] = "SENSITIVE"
			}
			delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), 0, 0, 200, use(s))
			if e != ErrCapture || !reflect.DeepEqual(delta, Delta{}) || strings.Contains(e.Error(), "SENSITIVE") {
				t.Fatal("invalid/uncertain delta escaped as partial success")
			}
		})
	}
}

func TestIncrementalInvalidArgumentsNeverOpen(t *testing.T) {
	open := func(*mysql.Config) (*sql.DB, error) {
		t.Fatal("invalid arguments opened a connection")
		return nil, nil
	}
	for _, tc := range []struct {
		after, overlap int64
		limit          int
	}{{-1, 0, 1}, {0, -1, 1}, {math.MinInt64, math.MaxInt64, 1}, {0, 0, 0}, {0, 0, spool.MaxRows + 1}} {
		delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), tc.after, tc.overlap, tc.limit, open)
		if e != ErrConfig || !reflect.DeepEqual(delta, Delta{}) {
			t.Fatal("invalid bounds accepted")
		}
	}
	for _, password := range [][]byte{nil, {0}, make([]byte, 1025)} {
		if _, e := probe(t.Context(), config(), password, open); e != ErrConfig {
			t.Fatal("invalid password accepted")
		}
		if _, e := readDelta(t.Context(), config(), password, 0, 0, 1, open); e != ErrConfig {
			t.Fatal("invalid password accepted")
		}
	}
}

func TestIncrementalProbe(t *testing.T) {
	for _, value := range []driver.Value{nil, int64(2154000999)} {
		s := incrementalFixture(t, step{needle: probeSQL, cols: []string{"MAX(movment_id)"}, rows: [][]driver.Value{{value}}})
		got, e := probe(t.Context(), config(), []byte("synthetic-password"), use(s))
		want, _ := value.(int64)
		if e != nil || got != want || len(s.args[10]) != 1 || s.args[10][0].Value != int64(4) {
			t.Fatal("probe NULL/maximum or binding", e)
		}
		assertIncrementalSnapshot(t, s)
	}
}

func TestIncrementalProbeAfterRead(t *testing.T) {
	s := incrementalFixture(t, deltaStep(captureRows(1, 3)))
	delta, e := readDelta(t.Context(), config(), []byte("synthetic-password"), 0, 0, 10, use(s))
	if e != nil {
		t.Fatal(e)
	}
	p := incrementalFixture(t, step{needle: probeSQL, cols: []string{"max"}, rows: [][]driver.Value{{int64(3)}}})
	got, e := probe(t.Context(), config(), []byte("synthetic-password"), use(p))
	if e != nil || got != delta.MaxID {
		t.Fatal("probe after read", e)
	}
	assertIncrementalSnapshot(t, s)
	assertIncrementalSnapshot(t, p)
}

func TestIncrementalProbeFailureDiscardsMaximum(t *testing.T) {
	for _, kind := range []string{"scan", "rollback", "catalog", "engine"} {
		t.Run(kind, func(t *testing.T) {
			s := incrementalFixture(t, step{needle: probeSQL, cols: []string{"max"}, rows: [][]driver.Value{{int64(123)}}})
			switch kind {
			case "scan":
				s.steps[10].rows[0][0] = "SENSITIVE"
			case "rollback":
				s.rollback = errors.New("SENSITIVE")
			case "catalog":
				s.steps[11].rows[0][1] = "bigint(20)"
			case "engine":
				s.steps[14].rows[0][0] = "MyISAM"
			}
			got, e := probe(context.Background(), config(), []byte("synthetic-password"), use(s))
			if got != 0 || e != ErrCapture {
				t.Fatal("uncertain maximum returned")
			}
		})
	}
}
