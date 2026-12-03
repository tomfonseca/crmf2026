package deviceauth

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/netip"

	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func pairStateProof(public ed25519.PublicKey) string {
	if len(public) != 32 {
		return "invalid"
	}
	return base64.RawURLEncoding.EncodeToString(public)
}

// lockPairState selects only an unambiguous original key and uses the SAME
// tenant/store/device lock order as authentication/revocation. No adoption.
func (s *Service) lockPairState(ctx context.Context, tx pgx.Tx, public ed25519.PublicKey) (Principal, error) {
	device, e := control.New(tx).PairStateDevice(ctx, public)
	if e != nil {
		return Principal{}, storage(e)
	}
	p, stored, e := s.lock(ctx, tx, uuid.UUID(device.Bytes))
	if e != nil {
		return Principal{}, e
	}
	if !hmac.Equal(public, stored) {
		return Principal{}, ErrDenied
	}
	return p, nil
}

// PairStateChallenge reveals no binding and does not enroll a device. Failure
// cannot distinguish uncommitted/in-flight/unknown/revoked: NEVER infer safe retry.
func (s *Service) PairStateChallenge(ctx context.Context, ip netip.Addr, public ed25519.PublicKey) (Challenge, error) {
	zero := Challenge{}
	if e := s.gate(ctx, "challenge", ip, pairStateProof(public)); e != nil {
		return zero, e
	}
	if len(public) != 32 {
		return zero, ErrDenied
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, e := s.lockPairState(ctx, tx, public)
	if e != nil {
		return zero, e
	}
	q := control.New(tx)
	if q.PruneDeviceChallenges(ctx, id(p.device)) != nil {
		return zero, ErrUnavailable
	}
	count, e := q.CountDeviceChallenges(ctx, id(p.device))
	if e != nil {
		return zero, ErrUnavailable
	}
	if count >= 5 {
		return zero, ErrRate
	}
	var nonce [32]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return zero, ErrUnavailable
	}
	hash := sha256.Sum256(nonce[:])
	key, e := uuid.NewV7()
	if e != nil {
		return zero, ErrUnavailable
	}
	expiry, e := q.InsertPairStateChallenge(ctx, control.InsertPairStateChallengeParams{ID: id(key), DeviceID: id(p.device), NonceHash: hash[:]})
	if e != nil {
		return zero, ErrUnavailable
	}
	if audit(ctx, q, p, "device.pair_state_challenge_issued") != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	return Challenge{key, base64.RawURLEncoding.EncodeToString(nonce[:]), expiry.Time}, nil
}

// ConfirmPairState confirms only the current active binding after fresh possession
// proof and commit. It NEVER returns a token, consumes a pairing code or re-pairs.
// Failed/lost confirmation may be followed by a NEW state challenge, not Pair.
func (s *Service) ConfirmPairState(ctx context.Context, ip netip.Addr, public ed25519.PublicKey, challenge uuid.UUID, rawNonce string, signature []byte) (Principal, error) {
	zero := Principal{}
	if e := s.gate(ctx, "token", ip, pairStateProof(public)); e != nil {
		return zero, e
	}
	if len(public) != 32 || challenge == uuid.Nil || len(rawNonce) != 43 || len(signature) != 64 {
		return zero, ErrDenied
	}
	nonce, e := base64.RawURLEncoding.Strict().DecodeString(rawNonce)
	if e != nil || len(nonce) != 32 || base64.RawURLEncoding.EncodeToString(nonce) != rawNonce {
		return zero, ErrDenied
	}
	defer clear(nonce)
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, e := s.lockPairState(ctx, tx, public)
	if e != nil {
		return zero, e
	}
	q := control.New(tx)
	c, e := q.LockDeviceChallenge(ctx, control.LockDeviceChallengeParams{ID: id(challenge), DeviceID: id(p.device)})
	if e != nil {
		return zero, storage(e)
	}
	hash := sha256.Sum256(nonce)
	if c.Purpose != "pair_state" || c.ConsumedAt.Valid || !hmac.Equal(c.NonceHash, hash[:]) {
		return zero, ErrDenied
	}
	valid := ed25519.Verify(public, deviceproof.PairStateMessage(public, challenge, nonce), signature)
	n, e := q.ConsumeDeviceChallenge(ctx, control.ConsumeDeviceChallengeParams{ID: id(challenge), DeviceID: id(p.device)})
	if e != nil {
		return zero, ErrUnavailable
	}
	if n != 1 {
		return zero, ErrDenied
	}
	action := "device.pair_state_confirmed"
	if !valid {
		action = "device.pair_state_rejected"
	}
	if audit(ctx, q, p, action) != nil || tx.Commit(ctx) != nil {
		return zero, ErrUnavailable
	}
	if !valid {
		return zero, ErrDenied
	}
	return p, nil
}
