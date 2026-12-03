package source

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/shared/rawsales"
)

func TestCycleMariaDB(t *testing.T) {
	c, password, admin := sourceMariaDBFixture(t)
	values := []string{}
	// Diverse raw decimals, signed IDs, NULL flags/amounts, two stores, day
	// boundaries and absent hours. No real ERP data or configurable endpoint.
	for store := 4; store <= 7; store += 3 {
		for i := 1; i <= 960; i++ {
			hour := []int{0, 10, 23}[i%3]
			net, deleted := "NULL", "NULL"
			if i%2 == 0 {
				net, deleted = "-0.01", "''"
			}
			values = append(values, fmt.Sprintf("(%d,%d,10,'2026-04-01 %02d:00:00',-1,-12.30,%s,8,'S',%s,'N',-3)", store, i, hour, net, deleted))
		}
		values = append(values, fmt.Sprintf("(%d,961,10,'2026-03-31 23:59:59',0,0.00,0.00,8,'S',NULL,'N',-3)", store))
		values = append(values, fmt.Sprintf("(%d,962,10,'2026-04-02 00:00:00',0,0.00,NULL,8,'S',NULL,'N',-3)", store))
	}
	admin("INSERT INTO gerente.movment VALUES " + strings.Join(values, ",") + ";")

	// Prove every fixture row, including the other store and adjacent days,
	// has identical MariaDB and Go CRCs (not only identical aggregate totals).
	_, e := readSource(t.Context(), c, password, openIncremental, func(ctx context.Context, tx *sql.Tx, _ soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, "SELECT "+strings.Join(projection(), ",")+","+rowCRCExpr()+" FROM gerente.movment ORDER BY filial_id,movment_id")
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var cells [12]*string
			var crc uint32
			dest := make([]any, 0, 13)
			for i := range cells {
				dest = append(dest, &cells[i])
			}
			dest = append(dest, &crc)
			if rows.Scan(dest...) != nil {
				return ErrCapture
			}
			if rawsales.RowCRC(rawsales.FromCells(cells)) != crc {
				t.Error("MariaDB/Go per-row CRC mismatch")
			}
			count++
		}
		if count != len(values) || rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		return nil
	})
	if e != nil {
		t.Fatal("per-row CRC proof failed", e)
	}

	w, e := dayWindow(c, "2026-04-01")
	if e != nil {
		t.Fatal(e)
	}
	_, e = readSource(t.Context(), c, password, openIncremental, func(ctx context.Context, tx *sql.Tx, _ soldcore.SourceMetadata) error {
		rows, e := tx.QueryContext(ctx, "EXPLAIN "+daySumSQL(), c.SourceStore, w.FromLocal, w.UntilLocal)
		if e != nil {
			return ErrCapture
		}
		defer rows.Close()
		cols, e := rows.Columns()
		if e != nil {
			return ErrCapture
		}
		count := 0
		for rows.Next() {
			cells := make([]sql.NullString, len(cols))
			dest := make([]any, len(cols))
			for i := range cells {
				dest[i] = &cells[i]
			}
			if rows.Scan(dest...) != nil {
				return ErrCapture
			}
			plan := map[string]string{}
			for i, col := range cols {
				plan[col] = cells[i].String
			}
			if plan["type"] != "range" || plan["key"] != "filial_id" {
				t.Error("checksum EXPLAIN must use type=range key=filial_id")
			}
			count++
		}
		if count != 1 || rows.Err() != nil || rows.Close() != nil {
			return ErrCapture
		}
		return nil
	})
	if e != nil {
		t.Fatal("checksum EXPLAIN failed", e)
	}

	start := time.Now()
	cycle, e := ReadCycle(t.Context(), c, password, "2026-04-01", 900, 10, 100)
	t.Logf("ReadCycle synthetic fixture: %s", time.Since(start))
	if e != nil || cycle.MaxID != 962 || len(cycle.Delta.Rows) != 72 || cycle.Delta.Truncated || cycle.Today.Total.Count != 960 || len(cycle.Today.Hours) != 3 {
		t.Fatal("cycle result", e)
	}
	all, e := ReadHours(t.Context(), c, password, "2026-04-01", []int{0, 10, 23}, 1000)
	if e != nil || all.Truncated || len(all.Rows) != 960 || rawsales.Sum(all.Rows) != cycle.Today.Total {
		t.Fatal("MariaDB/Go day total mismatch", e)
	}
	for _, hour := range cycle.Today.Hours {
		rows, e := ReadHours(t.Context(), c, password, "2026-04-01", []int{hour.Hour}, 1000)
		if e != nil || rawsales.Sum(rows.Rows) != hour.Sum {
			t.Fatal("hour sum mismatch", e)
		}
	}
	short, e := ReadHours(t.Context(), c, password, "2026-04-01", []int{23}, 3)
	if e != nil || !short.Truncated || len(short.Rows) != 3 {
		t.Fatal("hour lookahead", e)
	}
	for i, r := range short.Rows {
		if *r.Movement != strconv.Itoa(2+3*i) {
			t.Fatal("hour order changed")
		}
	}

	admin("UPDATE gerente.movment SET cancelado='S' WHERE filial_id=4 AND movment_id=1;")
	after, e := ReadDaySums(t.Context(), c, password, []string{"2026-04-01", "2026-03-31", "2026-03-30"})
	if e != nil || len(after) != 3 {
		t.Fatal("day sums", e)
	}
	for i, h := range cycle.Today.Hours {
		changed := !reflect.DeepEqual(h, after[0].Hours[i])
		if changed != (h.Hour == 10) {
			t.Fatal("cancellation changed wrong hour")
		}
	}
	if cycle.Today.Total == after[0].Total || after[0].Total.Count != 960 || after[1].Total.Count != 1 || len(after[2].Hours) != 0 || after[2].Total != (rawsales.Checksum{}) {
		t.Fatal("cancellation/day boundaries/empty day mismatch")
	}
}
