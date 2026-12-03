package source

import (
	"bytes"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/parquet-go/parquet-go"
)

func captureRows(first, n int) [][]driver.Value {
	out := make([][]driver.Value, n)
	for i := range out {
		out[i] = []driver.Value{"4", strconv.Itoa(first + i), "10", "2026-04-01 10:00:00", "1", "12.30", nil, "8", "S", nil, "N", "-3"}
	}
	return out
}
func captureFixture(t *testing.T, pages ...[][]driver.Value) *scripted {
	s := fixture(t)
	s.business = true
	for _, page := range pages {
		s.steps = append(s.steps, step{needle: "FROM gerente.movment FORCE INDEX (filial_id)", cols: projection(), rows: page})
	}
	s.steps = append(s.steps, fixture(t).steps[6:10]...)
	return s
}
func TestCaptureOneSnapshotPreservesRaw(t *testing.T) {
	for _, n := range []int{0, 201, 1000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			pages := [][][]driver.Value{}
			for first := 1; first <= n; first += 200 {
				size := n - first + 1
				if size > 200 {
					size = 200
				}
				pages = append(pages, captureRows(first, size))
			}
			if n%200 == 0 {
				pages = append(pages, nil)
			}
			script := captureFixture(t, pages...)
			root := filepath.Join(t.TempDir(), "spool")
			local, e := spool.Create(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer local.Close()
			receipt, e := captureLocal(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", local, use(script))
			if e != nil {
				t.Fatal(e)
			}
			if receipt.Rows != int64(n) || !receipt.LocalOnly || script.begins != 1 || script.rollbacks != 1 || script.at != len(script.steps) {
				t.Fatal("incomplete snapshot or raw count")
			}
			_, data, e := local.ReadReady(t.Context(), receipt.ID)
			if e != nil {
				t.Fatal(e)
			}
			values, e := parquet.Read[spool.Row](bytes.NewReader(data), int64(len(data)))
			if e != nil || len(values) != n {
				t.Fatal("raw decoder/count")
			}
			for i, r := range values {
				if r.Net != nil || r.Deleted != nil || *r.Operation != "8" || *r.BasePrice != "12.30" || *r.Product != "-3" || *r.Movement != strconv.Itoa(i+1) {
					t.Fatal("raw text/null/unsupported state lost")
				}
			}
			calls := 0
			for i, q := range script.queries {
				if !strings.Contains(q, "FROM gerente.movment") {
					continue
				}
				calls++
				a := script.args[i]
				if len(a) < 3 || a[0].Value != int64(4) || a[1].Value != "2026-04-01 00:00:00" || a[2].Value != "2026-04-02 00:00:00" {
					t.Fatal("wrong civil/store binding")
				}
				if calls > 1 && (len(a) != 6 || a[5].Value != int64((calls-1)*200)) {
					t.Fatal("cursor not from same snapshot")
				}
			}
			if calls != len(pages) {
				t.Fatal("unexpected retry or missing EOF")
			}
		})
	}
}
func TestCaptureFailureNeverSealsOrResumes(t *testing.T) {
	for _, kind := range []string{"late_error", "duplicate", "wrong_store", "projection", "catalog_race", "index_race", "engine_race", "rollback", "limit"} {
		t.Run(kind, func(t *testing.T) {
			s := captureFixture(t, captureRows(1, 200), captureRows(201, 1))
			switch kind {
			case "late_error":
				s.steps[11].late = errors.New("SENSITIVE")
			case "duplicate":
				s.steps[11].rows[0][1] = "200"
			case "wrong_store":
				s.steps[11].rows[0][0] = "7"
			case "projection":
				s.steps[11].cols = []string{"wrong"}
			case "catalog_race":
				s.steps[12].rows[0][1] = "bigint(20)"
			case "index_race":
				s.steps[14].rows[1][0] = "valor_tot"
			case "engine_race":
				s.steps[15].rows[0][0] = "MyISAM"
			case "rollback":
				s.rollback = errors.New("SENSITIVE")
			case "limit":
				s = captureFixture(t, captureRows(1, 200), captureRows(201, 200), captureRows(401, 200), captureRows(601, 200), captureRows(801, 200), captureRows(1001, 1))
			}
			root := filepath.Join(t.TempDir(), "spool")
			local, e := spool.Create(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			receipt, e := captureLocal(t.Context(), config(), []byte("synthetic-password"), "2026-04-01", local, use(s))
			if e != ErrCapture || receipt != (spool.Receipt{}) {
				t.Fatal("error/uncertain capture became partial success")
			}
			if s.begins != 1 || s.rollbacks != 1 {
				t.Fatal("source session replaced or not closed")
			}
			entries, e := os.ReadDir(root)
			if e != nil {
				t.Fatal(e)
			}
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".parquet") {
					id := strings.TrimSuffix(entry.Name(), ".parquet")
					if _, _, e = local.ReadReady(t.Context(), id); e == nil {
						t.Fatal("partial/raw footer adopted as ready")
					}
				}
			}
			_ = local.Close()
			local, e = spool.Open(t.Context(), root, 4)
			if e != nil {
				t.Fatal(e)
			}
			defer local.Close()
			if _, e = local.Begin(t.Context(), "2026-04-01"); e == nil {
				t.Fatal("resumed another snapshot after failure")
			}
		})
	}
}
