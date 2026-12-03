package app

import (
	"testing"
	"time"
)

func TestHistoryFromCivilMonthInSaoPaulo(t *testing.T) {
	for _, tt := range []struct {
		name, now string
		months    int
		want      string
	}{
		{"year rollover", "2026-01-31T12:00:00Z", 1, "2025-12-01"},
		{"twelve months leap day", "2024-02-29T12:00:00Z", 12, "2023-02-01"},
		{"one month without overflow", "2026-03-31T12:00:00Z", 1, "2026-02-01"},
		{"six months", "2026-12-03T12:00:00Z", 6, "2026-06-01"},
		{"UTC new month still previous local month", "2026-01-01T02:59:59Z", 1, "2025-11-01"},
		{"local new month", "2026-01-01T03:00:00Z", 1, "2025-12-01"},
		{"historic daylight saving", "2018-12-01T02:00:00Z", 1, "2018-11-01"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			now, e := time.Parse(time.RFC3339, tt.now)
			if e != nil {
				t.Fatal(e)
			}
			got, e := historyFrom(now, tt.months)
			if e != nil || got != tt.want {
				t.Fatalf("historyFrom = %q, %v; want %q", got, e, tt.want)
			}
		})
	}
}
