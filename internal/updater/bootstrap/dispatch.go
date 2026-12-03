package bootstrap

import (
	"context"
	"github.com/google/uuid"
)

// ClaimEffect durably consumes a V1 dispatch before native execution. A lost
// response/crash NEVER grants another dispatch, even if the target is absent.
// Legacy pending intents lack this fence and cannot be dispatched by new code.
// This is not publisher/elevation authority; the trusted worker checks those too.
func (s *Store) ClaimEffect(ctx context.Context, id uuid.UUID, target string) (Effect, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.claimEffect(ctx, id, target)
}
func (s *Store) claimEffect(ctx context.Context, id uuid.UUID, target string) (Effect, error) {
	r, e := s.load(ctx)
	if e != nil {
		return Effect{}, e
	}
	if id == uuid.Nil || !CanonicalEffectDigest(target) || r.Status.Interrupted {
		return Effect{}, ErrState
	}
	for i, effect := range r.NativeEffects {
		if effect.ID != id {
			continue
		}
		if effect.Outcome != "pending" || effect.Attempted || effect.DispatchVersion != 1 {
			return Effect{}, ErrUncertain
		}
		if effect.TargetSHA256 != target {
			return Effect{}, ErrState
		}
		r.NativeEffects[i].Attempted = true
		r.Status.Revision++
		if e = s.save(ctx, r, "native_dispatch_claimed"); e != nil {
			return Effect{}, e
		}
		return r.NativeEffects[i], nil
	}
	return Effect{}, ErrState
}
