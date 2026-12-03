package managed

import (
	"testing"
	"time"
)

func TestSelectQueueInterval(t *testing.T) {
	current := 5400 * time.Second // unchanged legacy installation profile
	for _, tc := range []struct {
		name    string
		seconds *int
		want    time.Duration
	}{
		{"profile", nil, 5400 * time.Second},
		{"effective", intervalPointer(10), 10 * time.Second},
		{"null retains effective", nil, 10 * time.Second},
		{"negative", intervalPointer(-1), 10 * time.Second},
		{"zero", intervalPointer(0), 10 * time.Second},
		{"below floor", intervalPointer(9), 10 * time.Second},
		{"above ceiling", intervalPointer(86401), 10 * time.Second},
		{"huge", intervalPointer(int(^uint(0) >> 1)), 10 * time.Second},
		{"change", intervalPointer(30), 30 * time.Second},
		{"ceiling", intervalPointer(86400), 86400 * time.Second},
		{"invalid keeps last", intervalPointer(1), 86400 * time.Second},
		{"decrease", intervalPointer(10), 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current = selectQueueInterval(current, tc.seconds)
			if current != tc.want {
				t.Fatalf("interval %v, want %v", current, tc.want)
			}
		})
	}
}

func intervalPointer(n int) *int { return &n }
