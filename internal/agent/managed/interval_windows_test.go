//go:build windows

package managed

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestObservationRemembersLatestValidIntervalWithoutChangingProfile(t *testing.T) {
	store, ops, peer := sessionFixture(t)
	original, e := os.ReadFile(filepath.Join(store.root, "config.json"))
	if e != nil {
		t.Fatal(e)
	}
	if got := ops.QueueInterval(); got != 5400*time.Second {
		t.Fatal("profile fallback", got)
	}
	h := store.HeartbeatMessage("dev", "amd64")
	for _, tc := range []struct {
		name         string
		config, beat *int
		queue        bool
		want         time.Duration
	}{
		{"config survives null heartbeat", intervalPointer(10), nil, false, 10 * time.Second},
		{"heartbeat is newest", intervalPointer(20), intervalPointer(30), false, 30 * time.Second},
		{"nulls retain", nil, nil, false, 30 * time.Second},
		{"unsafe policy retains", intervalPointer(1), intervalPointer(86401), false, 30 * time.Second},
		{"queue config applies", intervalPointer(15), nil, true, 15 * time.Second},
		{"queue null retains", nil, nil, true, 15 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peer.mu.Lock()
			peer.configInterval, peer.beatInterval = tc.config, tc.beat
			peer.mu.Unlock()
			if tc.queue {
				e = ops.QueueOnce(context.Background())
			} else {
				_, e = ops.Observe(context.Background(), h)
			}
			if e != nil {
				t.Fatal(e)
			}
			if got := ops.QueueInterval(); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	// A confirmed near-expiry sample still counts even if token refresh's
	// following config is null. All samples use the original identity.
	peer.mu.Lock()
	peer.at = peer.expiry.Add(-90 * time.Second)
	peer.configInterval = intervalPointer(25)
	peer.configIntervalOnce = true
	peer.mu.Unlock()
	if e = ops.QueueOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	if got := ops.QueueInterval(); got != 25*time.Second {
		t.Fatal("near-expiry policy erased by refresh", got)
	}
	actual, e := os.ReadFile(filepath.Join(store.root, "config.json"))
	if e != nil || !bytes.Equal(original, actual) {
		t.Fatal("installation profile changed", e)
	}
}
