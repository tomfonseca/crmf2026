package bootstrap

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
)

// EffectKind is a closed catalog, not a command/service/path supplied by a profile.
// This journal never executes any effect. A trusted installer must separately
// verify publisher, artifact, destination, account, and actual postconditions.
type EffectKind string

const (
	InstallUpdater  EffectKind = "install_updater"
	StartUpdater    EffectKind = "start_updater"
	ProtectDatabase EffectKind = "protect_database"
	RegisterAgent   EffectKind = "register_agent"
	StartAgent      EffectKind = "start_agent"
)

func (k EffectKind) Valid() bool {
	return k == InstallUpdater || k == StartUpdater || k == ProtectDatabase || k == RegisterAgent || k == StartAgent
}

// Effect is nonsecret intent/evidence metadata only. Digests must be of the
// canonical public execution plan / observation, NEVER passwords, codes, keys,
// ciphertext credentials, or arbitrary command output. No raw errors are saved.
type Effect struct {
	ID              uuid.UUID  `json:"id"`
	Kind            EffectKind `json:"kind"`
	TargetSHA256    string     `json:"target_sha256"`
	Outcome         string     `json:"outcome"`
	EvidenceSHA256  string     `json:"evidence_sha256"`
	DispatchVersion int        `json:"dispatch_version,omitempty"`
	Attempted       bool       `json:"attempted,omitempty"`
}

// CanonicalEffectDigest accepts a bounded lowercase public plan/evidence digest.
func CanonicalEffectDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && s == strings.ToLower(s)
}
func validEffects(effects []Effect) bool {
	if len(effects) > 32 {
		return false
	}
	kinds := map[EffectKind]Effect{}
	ids := map[uuid.UUID]bool{}
	pending := 0
	for _, e := range effects {
		if !e.Kind.Valid() || e.ID == uuid.Nil || ids[e.ID] || !CanonicalEffectDigest(e.TargetSHA256) || (e.DispatchVersion != 0 && e.DispatchVersion != 1) || (e.Attempted && e.DispatchVersion != 1) {
			return false
		}
		ids[e.ID] = true
		if previous, ok := kinds[e.Kind]; ok && (previous.Outcome != "not_applied" || previous.TargetSHA256 != e.TargetSHA256) {
			return false
		}
		kinds[e.Kind] = e
		switch e.Outcome {
		case "pending":
			pending++
			if e.EvidenceSHA256 != "" {
				return false
			}
		case "confirmed", "not_applied":
			if !CanonicalEffectDigest(e.EvidenceSHA256) {
				return false
			}
		default:
			return false
		}
	}
	return pending <= 1
}
func pendingEffect(r record) bool {
	for _, e := range r.NativeEffects {
		if e.Outcome == "pending" {
			return true
		}
	}
	return false
}
func confirmedEffect(r record, k EffectKind) bool {
	for _, e := range r.NativeEffects {
		if e.Kind == k && e.Outcome == "confirmed" {
			return true
		}
	}
	return false
}
func canBeginEffect(r record, k EffectKind) bool {
	s := r.Status
	if s.Interrupted || s.Stage == Complete {
		return false
	}
	switch k {
	case InstallUpdater:
		return s.Phase == "initialized" && s.Stage == AwaitingDatabase
	case StartUpdater:
		return s.Phase == "paired" && s.Stage == AwaitingDatabase && confirmedEffect(r, InstallUpdater)
	case ProtectDatabase:
		return s.Phase == "paired" && s.Stage == AwaitingDatabase && s.FirstHeartbeatConfirmed && confirmedEffect(r, StartUpdater)
	case RegisterAgent:
		return s.Phase == "paired" && s.Stage == DatabaseVerified && confirmedEffect(r, ProtectDatabase)
	case StartAgent:
		return s.Phase == "paired" && s.Stage == AgentRegistered && confirmedEffect(r, RegisterAgent)
	}
	return false
}
func effectGatesAdvance(r record, next Stage) bool {
	// Preserve legacy bootstrap records; the new installer opts into journaled
	// effects BEFORE updater registration. Once opted in it cannot skip gates.
	if len(r.NativeEffects) == 0 {
		return true
	}
	switch next {
	case DatabaseVerified:
		return confirmedEffect(r, ProtectDatabase)
	case AgentRegistered:
		return confirmedEffect(r, RegisterAgent)
	case Complete:
		return confirmedEffect(r, StartAgent)
	}
	return false
}

// BeginEffect durably records intent before the trusted caller may execute one
// native operation. Any existing pending intent requires read-only reconciliation,
// including after reopen/resume; this method NEVER returns a replay permission.
func (s *Store) BeginEffect(ctx context.Context, kind EffectKind, targetSHA256 string) (Effect, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Effect{}, e
	}
	if pendingEffect(r) {
		return Effect{}, ErrUncertain
	}
	if !kind.Valid() || !CanonicalEffectDigest(targetSHA256) || !canBeginEffect(r, kind) || len(r.NativeEffects) >= 32 {
		return Effect{}, ErrState
	}
	for _, old := range r.NativeEffects {
		if old.Kind == kind && (old.Outcome != "not_applied" || old.TargetSHA256 != targetSHA256) {
			return Effect{}, ErrState
		}
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return Effect{}, ErrState
	}
	effect := Effect{ID: id, Kind: kind, TargetSHA256: targetSHA256, Outcome: "pending", DispatchVersion: 1}
	r.NativeEffects = append(r.NativeEffects, effect)
	r.Status.Revision++
	if e = s.save(ctx, r, "native_effect_intent"); e != nil {
		return Effect{}, e
	}
	return effect, nil
}

// ResolveEffect records an independently observed postcondition of the ORIGINAL
// intent. It performs no retry or cleanup. Absence must be positively established
// by the native observer, never inferred from timeout/exit/error or missing reply.
// Confirming readiness remains the installer's responsibility, not this digest.
func (s *Store) ResolveEffect(ctx context.Context, id uuid.UUID, outcome, evidenceSHA256 string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return e
	}
	if id == uuid.Nil || (outcome != "confirmed" && outcome != "not_applied") || !CanonicalEffectDigest(evidenceSHA256) {
		return ErrState
	}
	for i, old := range r.NativeEffects {
		if old.ID != id {
			continue
		}
		if old.Outcome != "pending" {
			if old.Outcome == outcome && old.EvidenceSHA256 == evidenceSHA256 {
				return nil
			}
			return ErrState
		}
		r.NativeEffects[i].Outcome = outcome
		r.NativeEffects[i].EvidenceSHA256 = evidenceSHA256
		r.Status.Revision++
		return s.save(ctx, r, "native_effect_reconciled")
	}
	return ErrState
}
