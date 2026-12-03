package source

import (
	"fmt"
	"strings"
	"testing"
)

func TestHoursPageMariaDB(t *testing.T) {
	c, pw, admin := sourceMariaDBFixture(t)
	var values []string
	for i := 1; i <= 2001; i++ {
		values = append(values, fmt.Sprintf("(4,%d,10,'2026-04-01 10:00:00',1,10.00,10.00,2,'S','N','N',7)", i))
	}
	admin("INSERT INTO gerente.movment VALUES " + strings.Join(values, ",") + ";")
	cursor := HourCursor{}
	total := 0
	for page := 0; page < 3; page++ {
		result, e := ReadHoursPage(t.Context(), c, pw, "2026-04-01", 10, cursor, 1000)
		if e != nil || result.Next.ID <= cursor.ID {
			t.Fatal("no keyset progress", e)
		}
		total += len(result.Rows)
		cursor = result.Next
		if result.Truncated != (page < 2) {
			t.Fatal("wrong lookahead")
		}
	}
	if total != 2001 || cursor.ID != 2001 {
		t.Fatal("hour incomplete")
	}
	first, e := ReadHoursPage(t.Context(), c, pw, "2026-04-01", 10, HourCursor{}, 1000)
	if e != nil || len(first.Rows) != 1000 || *first.Rows[0].Movement != "1" {
		t.Fatal("hour restart", e)
	}
	for _, bad := range []HourCursor{{ID: 1}, {Time: "2026-04-01 11:00:00", ID: 1}, {Time: "2026-03-31 10:00:00", ID: 1}, {Time: "bad", ID: 1}} {
		if _, e := ReadHoursPage(t.Context(), c, pw, "2026-04-01", 10, bad, 1000); e != ErrConfig {
			t.Fatal("invalid cursor accepted", e)
		}
	}
}
