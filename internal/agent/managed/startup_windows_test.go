//go:build windows

package managed

import (
	"context"
	"errors"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"os"
	"testing"
)

func TestUpdateStartupNeedsFreshTrialVersionProcessAndSourceProbe(t *testing.T) {
	s, root := newStore(t)
	ctx := context.Background()
	trial := uuid.New()
	pid := uint32(os.Getpid())
	stamp, e := ProcessStamp(pid)
	if e != nil {
		t.Fatal(e)
	}
	observed := func(id, nonce uuid.UUID, v string, p uint32, st string) bool {
		t.Helper()
		ok, err := StartupObserved(ctx, root, id, nonce, v, p, st)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if observed(s.config.InstallationID, trial, "1.0.0", pid, stamp) {
		t.Fatal("health before probe")
	}
	diagnose := func(context.Context, source.Config, []byte) (source.Report, error) { return source.Report{}, nil }
	if s.probeStartup(ctx, trial, "1.0.0", diagnose) == nil {
		t.Fatal("unpaired health")
	}
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: s.config.ExpectedTenantID, StoreID: s.config.ExpectedStoreID}
	if s.phase(ctx, "initialized", "pair_attempted", rawprotocol.Identity{}) != nil || s.phase(ctx, "pair_attempted", "paired", identity) != nil {
		t.Fatal("fixture phase")
	}
	if s.probeStartup(ctx, trial, "1.0.0", func(context.Context, source.Config, []byte) (source.Report, error) {
		return source.Report{}, source.ErrRollback
	}) == nil {
		t.Fatal("source rollback error accepted")
	}
	if observed(s.config.InstallationID, trial, "1.0.0", pid, stamp) {
		t.Fatal("failed source marked healthy")
	}
	if e = s.probeStartup(ctx, trial, "1.0.0", diagnose); e != nil {
		t.Fatal(e)
	}
	if !observed(s.config.InstallationID, trial, "1.0.0", pid, stamp) {
		t.Fatal("matching health unavailable")
	}
	for _, test := range []struct {
		id, trial uuid.UUID
		v         string
		pid       uint32
		stamp     string
	}{
		{uuid.New(), trial, "1.0.0", pid, stamp}, {s.config.InstallationID, uuid.New(), "1.0.0", pid, stamp}, {s.config.InstallationID, trial, "1.0.1", pid, stamp}, {s.config.InstallationID, trial, "1.0.0", pid + 1, stamp}, {s.config.InstallationID, trial, "1.0.0", pid, stamp + "0"},
	} {
		if observed(test.id, test.trial, test.v, test.pid, test.stamp) {
			t.Fatal("stale/foreign health admitted")
		}
	}
	// A different trial overwrites, rather than adopting, the previous health.
	next := uuid.New()
	if e = s.probeStartup(ctx, next, "1.0.1", diagnose); e != nil {
		t.Fatal(e)
	}
	if observed(s.config.InstallationID, trial, "1.0.0", pid, stamp) {
		t.Fatal("old trial retained as current health")
	}
	if _, err := StartupObserved(ctx, root, uuid.Nil, next, "1.0.1", pid, stamp); !errors.Is(err, ErrState) {
		t.Fatal("nil binding")
	}
}
