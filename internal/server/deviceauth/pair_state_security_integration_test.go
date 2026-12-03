//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func pairStateSignature(t *testing.T, f *fixture, c deviceauth.Challenge) []byte {
	t.Helper()
	nonce, e := base64.RawURLEncoding.DecodeString(c.Nonce)
	if e != nil {
		t.Fatal(e)
	}
	return ed25519.Sign(f.private, deviceproof.PairStateMessage(f.public, c.ID, nonce))
}
func TestDevicePairStatePurposeIsolationAndImmutablePurpose(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	nonce, _ := base64.RawURLEncoding.DecodeString(c.Nonce)
	if _, e = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce))); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("state challenge minted token")
	}
	if _, e = f.core.Exec(f.ctx, "UPDATE core.device_challenges SET purpose='session' WHERE id=$1", c.ID); e == nil {
		t.Fatal("challenge purpose changed")
	}
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, pairStateSignature(t, f, c)); e != nil {
		t.Fatal("cross-purpose attempt broke real confirmation")
	}
	session, e := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, session.ID, session.Nonce, pairStateSignature(t, f, session)); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("session challenge confirmed binding")
	}
}
func TestDevicePairStateBadProofConsumedAndConcurrentProofOneWinner(t *testing.T) {
	f := setup(t)
	f.pair(t)
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	bad := make([]byte, 64)
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, bad); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("bad signature confirmed binding")
	}
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, pairStateSignature(t, f, c)); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("failed proof reusable")
	}
	c, e = f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	sig := pairStateSignature(t, f, c)
	results := make(chan error, 3)
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() { _, e := f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, sig); results <- e })
	}
	wg.Wait()
	close(results)
	winners := 0
	for e := range results {
		if e == nil {
			winners++
		} else if !errors.Is(e, deviceauth.ErrDenied) {
			t.Fatal("unexpected confirmation failure", e)
		}
	}
	if winners != 1 {
		t.Fatal("confirmation replay race")
	}
}
func TestDevicePairStateUnknownRevokedAndReplacementNeverAdopt(t *testing.T) {
	f := setup(t)
	// Absence is NOT a conclusion about a delayed Pair transaction or safe retry.
	if _, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("unregistered key received confirmation")
	}
	old := f.pair(t)
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	f.exec(t, "UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1", old.DeviceID())
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, pairStateSignature(t, f, c)); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("revoked binding confirmed")
	}
	replacementCode := syntheticCode()
	f.issue(t, replacementCode)
	replacement, private, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.Pair(f.ctx, f.ip, replacementCode, replacement, ed25519.Sign(private, deviceproof.PairMessage(replacementCode, replacement))); e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.PairStateChallenge(f.ctx, f.ip, f.public); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("old key adopted replacement")
	}
}
func TestDevicePairStateExpiredProofAndAuditRollback(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	nonce := sha256.Sum256([]byte(uuid.NewString()))
	hash := sha256.Sum256(nonce[:])
	expired := uuid.New()
	f.exec(t, "INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at,purpose)VALUES($1,$2,$3,statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute','pair_state')", expired, p.DeviceID(), hash[:])
	if _, e := f.service.ConfirmPairState(f.ctx, f.ip, f.public, expired, base64.RawURLEncoding.EncodeToString(nonce[:]), ed25519.Sign(f.private, deviceproof.PairStateMessage(f.public, expired, nonce[:]))); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("expired confirmation accepted")
	}
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	sig := pairStateSignature(t, f, c)
	f.exec(t, "REVOKE INSERT ON core.audit_log FROM crmf_core")
	got, e := f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, sig)
	f.exec(t, "GRANT INSERT ON core.audit_log TO crmf_core")
	if !errors.Is(e, deviceauth.ErrUnavailable) || got != (deviceauth.Principal{}) {
		t.Fatal("audit failure returned binding")
	}
	if got, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, sig); e != nil || got != p {
		t.Fatal("failed transaction consumed proof")
	}
}
