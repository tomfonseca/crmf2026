package source

import (
	"errors"
	"fmt"
	"github.com/crmf/crmf/internal/agent/spool"
	"testing"
)

func TestDaySnapshotStreamsBoundedPagesInOneTransaction(t *testing.T) {
	s := incrementalFixture(t, step{needle: "FROM gerente.movment FORCE INDEX (filial_id)", cols: projection(), rows: captureRows(1, 6001)})
	count, pages := 0, 0
	e := readDaySnapshot(t.Context(), config(), []byte("synthetic"), "2026-04-01", func(rows []spool.Row) error {
		if len(rows) > 1000 {
			t.Fatal("unbounded memory")
		}
		count += len(rows)
		pages++
		return nil
	}, use(s))
	if e != nil || count != 6001 || pages != 7 || s.begins != 1 || s.rollbacks != 1 || s.at != len(s.steps) {
		t.Fatal(e, count, pages)
	}
}
func TestDaySnapshotDoesNotCommitConsumerFailure(t *testing.T) {
	s := incrementalFixture(t, step{needle: "FROM gerente.movment FORCE INDEX (filial_id)", cols: projection(), rows: captureRows(1, 1001)})
	e := readDaySnapshot(t.Context(), config(), []byte("synthetic"), "2026-04-01", func([]spool.Row) error { return errors.New("synthetic disk failure") }, use(s))
	if e == nil || s.rollbacks != 1 {
		t.Fatal("failed snapshot escaped", e)
	}
}
func TestDaySnapshotTwelveMonthsMariaDB(t *testing.T) {
	c, pw, admin := sourceMariaDBFixture(t)
	for month := 1; month <= 12; month++ {
		day := fmt.Sprintf("2025-%02d-15", month)
		admin(fmt.Sprintf("INSERT INTO gerente.movment VALUES (4,%d,10,'%s 10:00:00',1,10.00,10.00,2,'S','N','N',7);", month, day))
		count := 0
		if e := ReadDaySnapshot(t.Context(), c, pw, day, func(rows []spool.Row) error { count += len(rows); return nil }); e != nil || count != 1 {
			t.Fatal(month, count, e)
		}
	}
}
