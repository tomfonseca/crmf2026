package managed

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"time"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/paircheck"
	"github.com/crmf/crmf/internal/shared/paircode"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

func (s *Store) client(roots *x509.CertPool) (*deviceclient.Client, error) {
	return deviceclient.New(s.deviceConfig(roots))
}
func (s *Store) Pair(ctx context.Context, code string, roots *x509.CertPool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero Status
	state, e := s.status(ctx)
	if e != nil || state.Phase != "initialized" || !paircode.Valid(code) {
		return zero, ErrState
	}
	key, pw, e := s.secrets()
	clear(pw)
	if e != nil {
		return zero, ErrState
	}
	defer clear(key)
	api, e := s.client(roots)
	if e != nil {
		return zero, ErrState
	}
	defer api.Close()
	public := key.Public().(ed25519.PublicKey)
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, deviceproof.PairMessage(code, public)))
	if s.phase(ctx, "initialized", "pair_attempted", rawprotocol.Identity{}) != nil {
		return zero, ErrState
	}
	response, e := api.PairDeviceWithResponse(ctx, ingestcontract.DevicePairInput{Code: &code, PublicKey: base64.RawURLEncoding.EncodeToString(public), Signature: &signature})
	if e != nil || response == nil || response.JSON201 == nil {
		return zero, ErrState
	}
	b := response.JSON201
	identity := rawprotocol.Identity{DeviceID: b.DeviceId, TenantID: b.TenantId, StoreID: b.StoreId}
	if s.phase(ctx, "pair_attempted", "paired", identity) != nil {
		return zero, ErrState
	}
	return s.status(ctx)
}
func (s *Store) RecoverPair(ctx context.Context, roots *x509.CertPool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var zero Status
	state, e := s.status(ctx)
	if e != nil || state.Phase != "pair_attempted" {
		return zero, ErrState
	}
	key, pw, e := s.secrets()
	clear(pw)
	if e != nil {
		return zero, ErrState
	}
	defer clear(key)
	api, e := s.client(roots)
	if e != nil {
		return zero, ErrState
	}
	defer api.Close()
	b, e := paircheck.Confirm(ctx, api, key)
	if e != nil {
		return zero, ErrState
	}
	if s.phase(ctx, "pair_attempted", "paired", rawprotocol.Identity{DeviceID: b.Device, TenantID: b.Tenant, StoreID: b.Store}) != nil {
		return zero, ErrState
	}
	return s.status(ctx)
}

// access reuses only an unexpired memory token bound to the ORIGINAL identity.
// Protected state/key is checked on every call; the server still checks revocation.
// Caller holds s.mu; tokenMu also permits transport 401 callbacks outside s.mu.
func (s *Store) access(ctx context.Context, roots *x509.CertPool) (string, rawprotocol.Identity, error) {
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		s.invalidateAccess()
		return "", rawprotocol.Identity{}, ErrState
	}
	key, pw, e := s.secrets()
	clear(pw)
	if e != nil {
		s.invalidateAccess()
		return "", rawprotocol.Identity{}, ErrState
	}
	defer clear(key)
	s.tokenMu.Lock()
	cached := s.accessCache
	if cached.identity != state.Identity || cached.origin != s.config.Origin {
		s.accessCache = cachedAccess{}
		cached = cachedAccess{}
	}
	s.tokenMu.Unlock()
	if cached.token != "" && time.Now().Add(10*time.Second).Before(cached.expiry) {
		return cached.token, state.Identity, nil
	}
	s.invalidateAccess()
	api, e := s.client(roots)
	if e != nil {
		return "", rawprotocol.Identity{}, ErrState
	}
	defer api.Close()
	challenge, e := api.ChallengeDeviceWithResponse(ctx, ingestcontract.DeviceChallengeInput{DeviceId: state.Identity.DeviceID})
	if e != nil {
		return "", rawprotocol.Identity{}, e
	}
	if challenge == nil || challenge.JSON200 == nil {
		return "", rawprotocol.Identity{}, ErrState
	}
	c := challenge.JSON200
	nonce, e := base64.RawURLEncoding.Strict().DecodeString(c.Nonce)
	if e != nil || len(nonce) != 32 {
		return "", rawprotocol.Identity{}, ErrState
	}
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, deviceproof.ChallengeMessage(state.Identity.DeviceID, c.ChallengeId, nonce)))
	token, e := api.ExchangeDeviceTokenWithResponse(ctx, ingestcontract.DeviceTokenInput{DeviceId: state.Identity.DeviceID, ChallengeId: c.ChallengeId, Nonce: &c.Nonce, Signature: &signature})
	if e != nil {
		return "", rawprotocol.Identity{}, e
	}
	if token == nil || token.JSON200 == nil {
		return "", rawprotocol.Identity{}, ErrState
	}
	if !token.JSON200.ExpiresAt.IsZero() && time.Now().Add(10*time.Second).Before(token.JSON200.ExpiresAt) {
		s.tokenMu.Lock()
		s.accessCache = cachedAccess{token: token.JSON200.AccessToken, identity: state.Identity, origin: s.config.Origin, expiry: token.JSON200.ExpiresAt}
		s.tokenMu.Unlock()
	}
	return token.JSON200.AccessToken, state.Identity, nil
}
