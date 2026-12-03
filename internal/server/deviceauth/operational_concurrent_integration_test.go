//go:build integration && linux

package deviceauth_test

import (
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
)

func TestOperationalConcurrentHeartbeatOneCadenceWinner(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	h := agentcontrol.Heartbeat{Schema: 1, AgentVersion: "1.0.0", Arch: "amd64"}
	results := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		go func() { <-start; _, e := f.service.Heartbeat(f.ctx, access.Token, h); results <- e }()
	}
	close(start)
	success, limited := 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			success++
		} else if errors.Is(e, deviceauth.ErrRate) {
			limited++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || limited != 1 {
		t.Fatal("cadence not serialized", success, limited)
	}
}
