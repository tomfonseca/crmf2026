package bootstrap

import (
	"context"
	"github.com/crmf/crmf/internal/agent/source"
)

// DatabaseConfiguration returns only public connection metadata, after binding
// ERP store/timezone/cadence to the original central destination. The caller
// closes the updater lease BEFORE a bounded diagnostic, transports the password
// only in memory, and never promotes an admin test to actual-account readiness.
func (s *Store) DatabaseConfiguration(ctx context.Context, p AgentPlan) (source.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return source.Config{}, e
	}
	if !s.matchesAgent(r, p) || r.Status.Phase != "paired" || r.Status.Stage != AwaitingDatabase || r.Status.Interrupted || !r.Status.FirstHeartbeatConfirmed || !confirmedEffect(r, StartUpdater) {
		return source.Config{}, ErrState
	}
	if r.JourneyPlans != nil && r.JourneyPlans.Agent != nil && !samePublicPlan(*r.JourneyPlans.Agent, p) {
		return source.Config{}, ErrState
	}
	for _, effect := range r.NativeEffects {
		if effect.Outcome == "pending" && effect.Attempted {
			return source.Config{}, ErrUncertain
		}
	}
	return p.Profile.Source, nil
}
