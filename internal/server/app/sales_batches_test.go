package app

import (
	"testing"
	"time"
)

func TestBatchState(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, raw, outcome, want, code string
		age                            time.Duration
		event                          bool
	}{
		{"new", "reserved", "", "receiving", "", 0, false},
		{"no events stalled", "uploading", "", "stalled", "", 16 * time.Minute, false},
		{"boundary", "uploading", "ok", "receiving", "", 15 * time.Minute, true},
		{"stalled", "uploading", "ok", "stalled", "", 15*time.Minute + time.Second, true},
		{"refused", "uploading", "refused", "failed", "hash_mismatch", time.Hour, true},
		{"error", "reserved", "error", "failed", "internal", time.Minute, true},
		{"received retry failure", "raw_received", "error", "received", "internal", time.Hour, true},
		{"received", "raw_received", "ok", "received", "", time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []BatchAttempt
			if tc.event {
				events = []BatchAttempt{{Outcome: tc.outcome, Code: tc.code, OccurredAt: now.Add(-tc.age)}}
			}
			state, code := batchState(tc.raw, now.Add(-tc.age), events, now)
			if state != tc.want || code != tc.code {
				t.Fatalf("got %s %s", state, code)
			}
		})
	}
	state, _ := batchState("uploading", now.Add(-time.Hour), []BatchAttempt{{Outcome: "ok", OccurredAt: now}}, now)
	if state != "receiving" {
		t.Fatal("recent event must reset stall clock")
	}
}
