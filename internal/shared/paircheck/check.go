// Package paircheck performs an explicit uncertain-pairing check using an
// existing original key. It has no pairing/token/key-generation capability.
package paircheck

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

var ErrUnconfirmed = errors.New("pairing state not confirmed; preserve original key and inspect authenticated state")

// API is deliberately limited to state confirmation. The owner supplies trusted
// HTTPS transport with deadlines, bounded responses and no redirects/cookies.
// deviceclient.New supplies the restricted HTTPS transport; the generated
// client alone is not a replacement, and neither implements key custody.
type API interface {
	ChallengePairStateWithResponse(context.Context, ingestcontract.PairStateChallengeInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ChallengePairStateResponse, error)
	ConfirmPairStateWithResponse(context.Context, ingestcontract.PairStateConfirmInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.ConfirmPairStateResponse, error)
}
type Binding struct{ Device, Tenant, Store uuid.UUID }

// Confirm performs exactly one challenge and at most one confirmation, no retry.
// Failure/401 is NOT proof of absent enrollment or permission to rotate/re-pair.
// The caller retains the original key; only a temporary clone is cleared here.
func Confirm(ctx context.Context, api API, original ed25519.PrivateKey) (Binding, error) {
	zero := Binding{}
	if ctx.Err() != nil || api == nil || len(original) != 64 || !bytes.Equal(ed25519.NewKeyFromSeed(original[:32]), original) {
		return zero, ErrUnconfirmed
	}
	bounded, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	key := ed25519.PrivateKey(bytes.Clone(original))
	defer clear(key)
	public := key.Public().(ed25519.PublicKey)
	encoded := base64.RawURLEncoding.EncodeToString(public)
	c, e := api.ChallengePairStateWithResponse(bounded, ingestcontract.PairStateChallengeInput{PublicKey: encoded})
	if e != nil || c == nil || c.HTTPResponse == nil || c.StatusCode() != 200 || c.JSON200 == nil || c.JSON200.ChallengeId == uuid.Nil || len(c.JSON200.Nonce) != 43 || c.HTTPResponse.Header.Get("Cache-Control") != "no-store" || len(c.HTTPResponse.Header.Values("Set-Cookie")) != 0 {
		return zero, ErrUnconfirmed
	}
	nonce, e := base64.RawURLEncoding.Strict().DecodeString(c.JSON200.Nonce)
	if e != nil || len(nonce) != 32 || base64.RawURLEncoding.EncodeToString(nonce) != c.JSON200.Nonce {
		return zero, ErrUnconfirmed
	}
	defer clear(nonce)
	if bounded.Err() != nil {
		return zero, ErrUnconfirmed
	}
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, deviceproof.PairStateMessage(public, c.JSON200.ChallengeId, nonce)))
	state, e := api.ConfirmPairStateWithResponse(bounded, ingestcontract.PairStateConfirmInput{PublicKey: encoded, ChallengeId: c.JSON200.ChallengeId, Nonce: &c.JSON200.Nonce, Signature: &signature})
	if bounded.Err() != nil || e != nil || state == nil || state.HTTPResponse == nil || state.StatusCode() != 200 || state.JSON200 == nil || state.HTTPResponse.Header.Get("Cache-Control") != "no-store" || len(state.HTTPResponse.Header.Values("Set-Cookie")) != 0 {
		return zero, ErrUnconfirmed
	}
	b := state.JSON200
	if b.DeviceId == uuid.Nil || b.TenantId == uuid.Nil || b.StoreId == uuid.Nil {
		return zero, ErrUnconfirmed
	}
	return Binding{b.DeviceId, b.TenantId, b.StoreId}, nil
}
