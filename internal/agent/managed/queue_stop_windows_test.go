//go:build windows

package managed

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestQueueStopDuringExistingSpoolPreflightDoesNotPoisonCustody(t *testing.T) {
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
	s, e := AdoptOriginal(context.Background(), filepath.Join(t.TempDir(), "queue-stop"), p, []byte("synthetic-stop-password"), uuid.New(), identity, key)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opened := 0
	accessed := false
	// Correct seam: Stop occurs AFTER paired status validation but immediately
	// BEFORE the real existing-spool SQLite preflight. No fake Open error/SCM/ERP.
	e = s.queueOnceWithOpener(ctx, nil, func(context.Context) (string, rawprotocol.Identity, error) {
		accessed = true
		return "", rawprotocol.Identity{}, ErrState
	}, func(preflight context.Context, root string, store int32) (*spool.Store, error) {
		opened++
		cancel()
		return spool.Open(preflight, root, store)
	})
	if e == nil || opened != 1 || accessed {
		t.Fatal("stop did not prevent queue/network work")
	}
	if state, err := s.Status(context.Background()); err != nil || state.Phase != "paired" {
		t.Fatal("cancelled read-only preflight poisoned original custody", err)
	}
	if e = s.Close(); e != nil {
		t.Fatal("normal Stop became failed closure", e)
	}
	// A genuine/unclassified preflight fault MUST still poison the owner. The
	// fix is bounded quiescence, not treating arbitrary errors as cancellation.
	faulted, e := Open(context.Background(), s.root)
	if e != nil {
		t.Fatal(e)
	}
	defer faulted.Close()
	e = faulted.queueOnceWithOpener(context.Background(), nil, func(context.Context) (string, rawprotocol.Identity, error) {
		t.Fatal("storage failure reached auth")
		return "", rawprotocol.Identity{}, ErrState
	}, func(context.Context, string, int32) (*spool.Store, error) { return nil, spool.ErrState })
	if e == nil {
		t.Fatal("storage fault ignored")
	}
	if _, e = faulted.Status(context.Background()); e == nil {
		t.Fatal("unknown storage failure lost custody fence")
	}
}
