package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// AgentPlan is canonical PUBLIC metadata. Password/key/ciphertext never belongs
// here. The GUI supplies the database password separately over its inherited pipe.
type AgentPlan struct {
	Protocol       string          `json:"protocol"`
	InstallationID uuid.UUID       `json:"installation_id"`
	AgentRoot      string          `json:"agent_root"`
	Profile        managed.Profile `json:"profile"`
}

func (p AgentPlan) Valid() bool {
	if p.Protocol != "agent-adoption/v1" || p.InstallationID == uuid.Nil || !filepath.IsAbs(p.AgentRoot) || filepath.Clean(p.AgentRoot) != p.AgentRoot || p.Profile.ExpectedDeviceID == nil {
		return false
	}
	b, e := json.Marshal(p.Profile)
	if e != nil {
		return false
	}
	_, e = managed.ReadProfile(bytes.NewReader(b))
	return e == nil
}
func (p AgentPlan) Digest() (string, error) {
	if !p.Valid() {
		return "", ErrState
	}
	b, _ := json.Marshal(p)
	return digest(b), nil
}
func DecodeAgentPlan(raw []byte) (AgentPlan, error) {
	var p AgentPlan
	if decode(raw, &p, 4096) != nil || !p.Valid() {
		return AgentPlan{}, ErrState
	}
	return p, nil
}
func relatedRoots(a, b string) bool {
	a = strings.ToLower(filepath.Clean(a))
	b = strings.ToLower(filepath.Clean(b))
	sep := string(filepath.Separator)
	return a == b || strings.HasPrefix(a, b+sep) || strings.HasPrefix(b, a+sep)
}

// matchesAgent binds numeric ERP store, timezone and cadence to the original
// central prevalidation, not editable GUI fields. Legacy profiles remain
// readable, but cannot silently acquire these missing authoritative facts.
func (s *Store) matchesAgent(r record, p AgentPlan) bool {
	d := s.config.Profile.Destination
	return p.Valid() && d != nil && d.Valid() && d.Identity == r.Status.Identity && !relatedRoots(s.root, p.AgentRoot) && p.InstallationID == r.Status.InstallationID && p.Profile.Origin == s.config.Profile.Origin && *p.Profile.ExpectedDeviceID == r.Status.Identity.DeviceID && p.Profile.ExpectedTenantID == r.Status.Identity.TenantID && p.Profile.ExpectedStoreID == r.Status.Identity.StoreID && p.Profile.Source.SourceStore == d.SourceStore && p.Profile.Source.Timezone == d.Timezone && p.Profile.IntervalSeconds == int(d.HotInterval)
}
func (s *Store) adoptionIntent(ctx context.Context, id uuid.UUID, p AgentPlan) (Effect, error) {
	r, e := s.load(ctx)
	if e != nil {
		return Effect{}, e
	}
	hash, e := p.Digest()
	if e != nil || !s.matchesAgent(r, p) || r.Status.Phase != "paired" || r.Status.Stage != AwaitingDatabase || !r.Status.FirstHeartbeatConfirmed || !confirmedEffect(r, StartUpdater) {
		return Effect{}, ErrState
	}
	for _, effect := range r.NativeEffects {
		if effect.ID == id && effect.Kind == ProtectDatabase && effect.Outcome == "pending" && effect.TargetSHA256 == hash {
			return effect, nil
		}
	}
	return Effect{}, ErrState
}

// AdoptAgent is the ONLY updater-to-agent identity handoff. Original key stays
// in this privileged process; there is no key export/import CLI, token transfer,
// second pairing, ciphertext copy, or adoption of an existing agent directory.
// It consumes dispatch durably BEFORE key decryption/target creation. On any
// uncertainty, preserve both namespaces and inspect the original effect instead.
func (s *Store) AdoptAgent(ctx context.Context, id uuid.UUID, p AgentPlan, password []byte) (AdoptionObservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(password) < 1 || len(password) > 1024 || bytes.IndexByte(password, 0) >= 0 {
		return AdoptionObservation{}, ErrState
	}
	effect, e := s.adoptionIntent(ctx, id, p)
	if e != nil {
		return AdoptionObservation{}, e
	}
	if _, e = s.claimEffect(ctx, id, effect.TargetSHA256); e != nil {
		return AdoptionObservation{}, e
	}
	key, e := s.key()
	if e != nil {
		return AdoptionObservation{}, ErrUncertain
	}
	defer clear(key)
	target, e := managed.AdoptOriginal(ctx, p.AgentRoot, p.Profile, password, p.InstallationID, s.config.Profile.Identity, key)
	if e != nil {
		return AdoptionObservation{}, ErrUncertain
	}
	if target.Close() != nil {
		return AdoptionObservation{}, ErrUncertain
	}
	return s.observeAgent(ctx, id, p)
}

type AdoptionObservation struct {
	Protocol       string    `json:"protocol"`
	EffectID       uuid.UUID `json:"effect_id"`
	InstallationID uuid.UUID `json:"installation_id"`
	rawprotocol.Identity
	TargetSHA256           string `json:"target_sha256"`
	PublicKey              string `json:"public_key"`
	ProtectedConfiguration bool   `json:"protected_configuration"`
	OriginalIdentity       bool   `json:"original_identity"`
	ActualAccountVerified  bool   `json:"actual_account_verified"`
	DatabaseVerified       bool   `json:"database_verified"`
	AgentReady             bool   `json:"agent_ready"`
}

func (o AdoptionObservation) Digest() (string, error) {
	public, e := base64.RawURLEncoding.Strict().DecodeString(o.PublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize || o.Protocol != "agent-adoption-observation/v1" || o.EffectID == uuid.Nil || o.InstallationID == uuid.Nil || !o.Identity.Valid() || !CanonicalEffectDigest(o.TargetSHA256) || !o.ProtectedConfiguration || !o.OriginalIdentity || o.ActualAccountVerified || o.DatabaseVerified || o.AgentReady {
		return "", ErrState
	}
	b, _ := json.Marshal(o)
	return digest(b), nil
}

// ObserveAgent checks the ORIGINAL attempt independently; never writes target,
// clears/retries an intent, contacts ERP/central, starts a service or advances.
func (s *Store) ObserveAgent(ctx context.Context, id uuid.UUID, p AgentPlan) (AdoptionObservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.observeAgent(ctx, id, p)
}
func (s *Store) observeAgent(ctx context.Context, id uuid.UUID, p AgentPlan) (AdoptionObservation, error) {
	effect, e := s.adoptionIntent(ctx, id, p)
	if e != nil {
		return AdoptionObservation{}, e
	}
	if !effect.Attempted || effect.DispatchVersion != 1 {
		return AdoptionObservation{}, ErrUncertain
	}
	public, e := base64.RawURLEncoding.Strict().DecodeString(s.config.PublicKey)
	if e != nil || len(public) != ed25519.PublicKeySize {
		return AdoptionObservation{}, ErrState
	}
	target, e := managed.Open(ctx, p.AgentRoot)
	if e != nil {
		return AdoptionObservation{}, ErrUncertain
	}
	state, e := target.VerifyOriginal(ctx, p.Profile, p.InstallationID, s.config.Profile.Identity, public)
	closeErr := target.Close()
	if e != nil || closeErr != nil {
		return AdoptionObservation{}, ErrUncertain
	}
	o := AdoptionObservation{Protocol: "agent-adoption-observation/v1", EffectID: id, InstallationID: state.InstallationID, Identity: state.Identity, TargetSHA256: effect.TargetSHA256, PublicKey: s.config.PublicKey, ProtectedConfiguration: true, OriginalIdentity: true}
	if _, e = o.Digest(); e != nil {
		return AdoptionObservation{}, e
	}
	return o, nil
}
