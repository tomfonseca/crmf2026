package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
)

func TestDashboardDateContract(t *testing.T) {
	for _, v := range [][2]string{{"2026-01-01", "2026-12-31"}, {"2024-01-01", "2024-12-31"}, {"2026-02-01", "2026-02-28"}} {
		if _, _, err := ParseDashboardDates(v[0], v[1]); err != nil {
			t.Fatal(v, err)
		}
	}
	for _, v := range [][2]string{{"", ""}, {"2026-1-01", "2026-01-02"}, {"2026-02-30", "2026-03-01"}, {"2026-02-02", "2026-02-01"}, {"2024-01-01", "2025-01-01"}, {"1999-01-01", "1999-02-01"}, {"2100-12-31", "2101-01-01"}} {
		if _, _, err := ParseDashboardDates(v[0], v[1]); !errors.Is(err, ErrDashboardFilter) {
			t.Fatal("invalid date range accepted", v)
		}
	}
	for _, v := range []struct {
		now    string
		months int
		want   string
	}{{"2026-03-31", 1, "2026-02-28"}, {"2024-03-31", 1, "2024-02-29"}, {"2024-02-29", 12, "2023-02-28"}, {"2026-01-31", 1, "2025-12-31"}} {
		now, err := time.Parse("2006-01-02", v.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := historyStart(now, v.months); got != v.want {
			t.Fatal(got, v.want)
		}
	}
	if _, err := NewDashboard(nil, nil).Read(context.Background(), "2026-01-01", "2026-01-31", uuid.Nil); !errors.Is(err, auth.ErrForbidden) {
		t.Fatal("anonymous dashboard")
	}
}
