package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"path/filepath"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

type adoptedIdentity struct {
	installation uuid.UUID
	identity     rawprotocol.Identity
	key          ed25519.PrivateKey
}

// AdoptOriginal creates only a NEW protected namespace using an already paired
// installation's ORIGINAL key. This is an in-process privileged-worker seam,
// never a CLI/import format or a second enrollment. The caller must own the
// original protected updater journal, confirmed receipt and one-shot intent.
// Key/password are resealed into agent custody, never copied as ciphertext or
// written plaintext. This function grants no ERP/capture/service authority.
func AdoptOriginal(ctx context.Context, root string, p Profile, password []byte, installation uuid.UUID, identity rawprotocol.Identity, key ed25519.PrivateKey) (*Store, error) {
	if ctx.Err() != nil || !filepath.IsAbs(root) || filepath.Clean(root) != root || !validProfile(p) || installation == uuid.Nil || !identity.Valid() || p.ExpectedDeviceID == nil || *p.ExpectedDeviceID != identity.DeviceID || p.ExpectedTenantID != identity.TenantID || p.ExpectedStoreID != identity.StoreID || len(key) != ed25519.PrivateKeySize {
		return nil, ErrState
	}
	derived := ed25519.NewKeyFromSeed(key[:ed25519.SeedSize])
	defer clear(derived)
	if !bytes.Equal(derived, key) {
		return nil, ErrState
	}
	return createInstallation(ctx, root, p, password, &adoptedIdentity{installation, identity, key})
}

// VerifyOriginal independently reads the protected target and checks the exact
// public plan and ORIGINAL public key. Caller must preserve its original intent
// on any error; absence/timeout/error never permits rewriting an existing root.
// This is privileged custody inspection, NOT actual service-account acceptance.
func (s *Store) VerifyOriginal(ctx context.Context, p Profile, installation uuid.UUID, identity rawprotocol.Identity, public ed25519.PublicKey) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, e := s.status(ctx)
	if e != nil || len(public) != ed25519.PublicKeySize || state.Phase != "paired" || state.InstallationID != installation || state.Identity != identity {
		return Status{}, ErrState
	}
	expected, e := json.Marshal(Config{Version: 1, InstallationID: installation, Profile: p})
	if e != nil || !bytes.Equal(expected, s.configBytes) {
		return Status{}, ErrState
	}
	key, password, e := s.secrets()
	defer clear(key)
	defer clear(password)
	if e != nil || !bytes.Equal(key.Public().(ed25519.PublicKey), public) {
		return Status{}, ErrState
	}
	return state, nil
}
