package app

import (
	"testing"
	"time"
)

func TestSyncStatePriority(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-time.Minute)
	contactBoundary := now.Add(-300 * time.Second)
	old := now.Add(-301 * time.Second)
	age := int64(61)
	boundary := int64(60)
	h := 50
	done := 100
	tests := []struct {
		name, status string
		contact      *time.Time
		interval     int
		age          *int64
		inspection   int
		history      *int
		want         string
	}{
		{"none", "none", &old, 30, &age, 1, &h, "none"},
		{"pending", "pending", &old, 30, &age, 1, &h, "pending"},
		{"contact", "active", &old, 30, &age, 1, &h, "no_contact"},
		{"contact boundary", "active", &contactBoundary, 30, nil, 0, nil, "ok"},
		{"missing contact", "active", nil, 30, nil, 0, nil, "no_contact"},
		{"inspection", "active", &fresh, 30, &age, 1, &h, "inspection"},
		{"late", "active", &fresh, 30, &age, 0, &h, "late"},
		{"history", "active", &fresh, 30, &boundary, 0, &h, "initial"},
		{"completed", "active", &fresh, 30, nil, 0, &done, "ok"},
		{"no history even initial mode", "active", &fresh, 30, nil, 0, nil, "ok"},
		{"slow plan contact threshold", "active", &old, 120, nil, 0, nil, "ok"},
		{"slow plan late threshold", "active", &fresh, 120, &age, 0, nil, "ok"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SyncState(tt.status, now, tt.contact, tt.interval, tt.age, tt.inspection, tt.history); got != tt.want {
				t.Fatalf("got %s want %s", got, tt.want)
			}
		})
	}
	for _, version := range []int{1, 2, 3} {
		t.Run(time.Duration(version).String(), func(t *testing.T) {
			applied := now.Add(-61 * time.Second)
			a := syncAge(now, nil, &applied)
			if SyncState("active", now, &fresh, 30, a, 0, nil) != "late" {
				t.Fatal("legacy fallback")
			}
			if syncAge(now, nil, nil) != nil {
				t.Fatal("fabricated age")
			}
		})
	}
}
