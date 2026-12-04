package main

import (
	"context"
	"testing"
	"time"
)

func TestSetupWaitAcceptsSCMRecoveryOnlyAfterConfirmedRunning(t *testing.T) {
	for _, recover := range []bool{false, true} {
		start := time.Unix(0, 0)
		at := start
		queries := 0
		err := waitSetupService(t.Context(), func() (bool, error) { queries++; return recover && at.Sub(start) >= 62*time.Second, nil }, func() time.Time { return at }, func(context.Context) error { at = at.Add(time.Second); return nil })
		if recover && (err != nil || queries != 63) {
			t.Fatalf("SCM recovery rejected: %v %d", err, queries)
		}
		if !recover && (err == nil || at.Sub(start) != 90*time.Second) {
			t.Fatalf("premature startup verdict: %v %v", err, at)
		}
	}
}

func TestSetupWaitHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := waitSetupService(ctx, func() (bool, error) { t.Fatal("probe after cancellation"); return false, nil }, time.Now, func(context.Context) error { return nil }); err != context.Canceled {
		t.Fatal(err)
	}
}
