//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
)

func TestDevicePairStateConfirmsLostBindingWithoutReenrollment(t *testing.T) {
	f := setup(t)
	original := f.pair(t) // Result deliberately unavailable to the resuming flow.
	c, e := f.service.PairStateChallenge(f.ctx, f.ip, f.public)
	if e != nil {
		t.Fatal(e)
	}
	nonce, e := base64.RawURLEncoding.DecodeString(c.Nonce)
	if e != nil {
		t.Fatal(e)
	}
	signature := ed25519.Sign(f.private, deviceproof.PairStateMessage(f.public, c.ID, nonce))
	got, e := f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, signature)
	if e != nil || got != original {
		t.Fatal("original key could not confirm committed binding")
	}
	if _, e = f.service.ConfirmPairState(f.ctx, f.ip, f.public, c.ID, c.Nonce, signature); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("state proof replay accepted")
	}
	// Confirmation is not session issuance, re-pairing or authority for batch IO.
	var pairs, sessions int
	if f.admin.QueryRow(f.ctx, "SELECT (SELECT count(*) FROM core.audit_log WHERE actor_device_id=$1 AND action='device.paired'),(SELECT count(*) FROM core.device_sessions WHERE device_id=$1)", original.DeviceID()).Scan(&pairs, &sessions) != nil || pairs != 1 || sessions != 0 {
		t.Fatal("confirmation mutated enrollment or minted session")
	}
	if _, e = f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("confirmation reopened consumed pairing code")
	}
}
