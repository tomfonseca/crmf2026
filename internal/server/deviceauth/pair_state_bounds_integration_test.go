//go:build integration && linux

package deviceauth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/google/uuid"
)

func TestDevicePairStateSharesChallengeBoundAndWorksWhenCommerciallySuspended(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	f.exec(t, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant)
	f.exec(t, "UPDATE core.stores SET status='inactive' WHERE id=$1", f.store)
	for i := range 5 {
		var e error
		if i%2 == 0 {
			_, e = f.service.PairStateChallenge(f.ctx, f.ip, f.public)
		} else {
			_, e = f.service.Challenge(f.ctx, f.ip, p.DeviceID())
		}
		if e != nil {
			t.Fatal("identity confirmation blocked by commercial policy", e)
		}
	}
	if _, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public); !errors.Is(e, deviceauth.ErrRate) {
		t.Fatal("state challenge bypassed shared cap")
	}
	if _, e := f.service.Challenge(f.ctx, f.ip, p.DeviceID()); !errors.Is(e, deviceauth.ErrRate) {
		t.Fatal("session challenge bypassed shared cap")
	}
}
func TestDevicePairStateAmbiguousHistoricalKeyFailsClosed(t *testing.T) {
	f := setup(t)
	f.pair(t)
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	// Deliberate corruption fixture; ordinary Pair never permits key reuse.
	f.exec(t, "INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at,revoked_at)VALUES($1,$2,$3,$4,'revoked',clock_timestamp(),clock_timestamp())", uuid.New(), f.tenant, f.store, f.public)
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, pairStateSignature(t, f, c)); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("ambiguous historical binding selected")
	}
}
func TestDevicePairStateWaitsForConcurrentRevocationAndDoesNotConfirmStaleKey(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	sig := pairStateSignature(t, f, c)
	tx, e := f.admin.Begin(f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for _, entry := range []struct {
		q   string
		arg any
	}{{"SELECT id FROM core.tenants WHERE id=$1 FOR UPDATE", f.tenant}, {"SELECT id FROM core.stores WHERE id=$1 FOR UPDATE", f.store}, {"UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1", p.DeviceID()}} {
		if _, e = tx.Exec(f.ctx, entry.q, entry.arg); e != nil {
			t.Fatal(e)
		}
	}
	done := make(chan error, 1)
	go func() { _, e := f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, sig); done <- e }()
	select {
	case <-done:
		t.Fatal("confirmation bypassed revocation locks")
	case <-time.After(30 * time.Millisecond):
	}
	if tx.Commit(f.ctx) != nil {
		t.Fatal("revocation fixture failed")
	}
	select {
	case e := <-done:
		if !errors.Is(e, deviceauth.ErrDenied) {
			t.Fatal("stale key confirmed after revocation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("confirmation did not release")
	}
}
