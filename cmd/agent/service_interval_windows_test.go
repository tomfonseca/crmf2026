//go:build windows

package main

import (
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

func TestSCMQueueFollowsChangedConfigWithinOneCycle(t *testing.T) {
	root, roots, peer := serviceFixture(t, true)
	peer.mu.Lock()
	peer.mode = "interval"
	peer.queueReads = make(chan time.Time, 8)
	reads := peer.queueReads
	peer.mu.Unlock()
	requests := make(chan svc.ChangeRequest, 1)
	updates := make(chan svc.Status, 8)
	done := make(chan uint32, 1)
	finished := make(chan struct{})
	t.Cleanup(func() {
		close(requests)
		select {
		case <-finished:
		case <-time.After(60 * time.Second):
			t.Error("service not quiescent")
		}
	})
	go func() {
		defer close(finished)
		_, code := (&queueService{root: root, roots: roots}).Execute(nil, requests, updates)
		done <- code
	}()
	var previous time.Time
	for i := 0; i < 3; i++ {
		select {
		case at := <-reads:
			if i > 0 {
				want := time.Duration(9+i) * time.Second // 10s, then 11s
				if elapsed := at.Sub(previous); elapsed < want || elapsed > want+20*time.Second {
					t.Fatalf("queue cadence %v; expected %v (not profile's 60s)", elapsed, want)
				}
			}
			previous = at
		case code := <-done:
			t.Fatal("service stopped before cadence proof", code)
		case <-time.After(55 * time.Second):
			t.Fatal("queue still following installed interval")
		}
	}
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal("unclean stop", code)
		}
	// The signal above marks the config read, not queue completion. Stop may
	// therefore wait for the existing noncancellable 5s local preflight plus
	// native DPAPI/SQLite/lease cleanup on a loaded Windows host. The separate
	// blocked-HTTP fixture still checks prompt network cancellation in 5s.
	case <-time.After(15 * time.Second):
		t.Fatal("stop did not quiesce service")
	}
	peer.mu.Lock()
	defer peer.mu.Unlock()
	if peer.auth != 1 || peer.beats != 1 {
		t.Fatal("queue cadence changed heartbeat or replayed auth", peer.auth, peer.beats)
	}
}
