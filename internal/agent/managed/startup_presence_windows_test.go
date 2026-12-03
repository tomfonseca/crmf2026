//go:build windows

package managed

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestStartupConfirmationRequiresProbeIdentityAndCurrentProcess(t *testing.T) {
	// Native DPAPI/custody fixture only; simulated DB diagnostic/server response.
	// No SCM, ERP, central, real service account or installed state is accessed.
	ctx := context.Background()
	p, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: p.ExpectedTenantID, StoreID: p.ExpectedStoreID}
	p.ExpectedDeviceID = &identity.DeviceID
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	defer clear(key)
	id, trial := uuid.New(), uuid.New()
	root := filepath.Join(t.TempDir(), "startup-confirmation")
	s, e := AdoptOriginal(ctx, root, p, []byte("synthetic-startup-password"), id, identity, key)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	now := time.Now().UTC()
	c := agentcontrol.Config{Schema: 1, Identity: identity, ServerTime: now, SessionExpires: now.Add(10 * time.Minute), HeartbeatInterval: 60, Commands: []string{}}
	c.Version = c.Digest()
	if !c.Valid() {
		t.Fatal("invalid fixture configuration")
	}
	if e = s.ConfirmStartupPresence(ctx, trial, "0.2.0", c); e == nil {
		t.Fatal("heartbeat alone manufactured diagnostic")
	}
	calls := 0
	if e = s.probeStartup(ctx, trial, "0.2.0", func(context.Context, source.Config, []byte) (source.Report, error) {
		calls++
		return source.Report{}, nil
	}); e != nil || calls != 1 {
		t.Fatal("synthetic probe", e)
	}
	wrong := c
	wrong.DeviceID = uuid.New()
	wrong.Version = wrong.Digest()
	if e = s.ConfirmStartupPresence(ctx, trial, "0.2.0", wrong); e == nil {
		t.Fatal("other identity accepted")
	}
	if e = s.ConfirmStartupPresence(ctx, uuid.New(), "0.2.0", c); e == nil {
		t.Fatal("other trial accepted")
	}
	if e = s.ConfirmStartupPresence(ctx, trial, "0.2.0", c); e != nil {
		t.Fatal("confirmation not saved", e)
	}
	pid := uint32(os.Getpid())
	stamp, e := ProcessStamp(pid)
	if e != nil {
		t.Fatal(e)
	}
	result, e := StartupConfirmed(ctx, root, id, trial, "0.2.0", pid, stamp, identity)
	if e != nil || result.ConfigurationVersion != c.Version || !result.ServerTime.Equal(now) {
		t.Fatal("confirmation not independently readable", e)
	}
	if _, e = StartupConfirmed(ctx, root, id, trial, "0.2.0", pid, stamp+"stale", identity); e == nil {
		t.Fatal("stale process stamp accepted")
	}
	if _, e = StartupConfirmed(ctx, root, id, uuid.New(), "0.2.0", pid, stamp, identity); e == nil {
		t.Fatal("stale trial accepted")
	}
	if _, e = StartupConfirmed(ctx, root, id, trial, "0.2.1", pid, stamp, identity); e == nil {
		t.Fatal("wrong version accepted")
	}
}
