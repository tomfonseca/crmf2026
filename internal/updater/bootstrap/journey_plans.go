package bootstrap

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/crmf/crmf/internal/installer/serviceproof"
)

const journeyPlansProtocol = "installer-plans/v1"

// JourneyPlans is the immutable PUBLIC execution context retained across UI or
// worker interruption. Password/code/key/token/ciphertext have no field here.
// It is installer metadata, not proof of publisher/account/DB/central readiness.
type JourneyPlans struct {
	Protocol     string             `json:"protocol"`
	Updater      serviceproof.Plan  `json:"updater"`
	Agent        *AgentPlan         `json:"agent,omitempty"`
	AgentService *serviceproof.Plan `json:"agent_service,omitempty"`
	AgentVersion string             `json:"agent_version,omitempty"`
}

func (p JourneyPlans) Valid() bool {
	if p.Protocol != journeyPlansProtocol || !p.Updater.Valid() || p.Updater.Service != serviceproof.Updater {
		return false
	}
	if p.Agent == nil {
		return p.AgentService == nil && p.AgentVersion == ""
	}
	if !p.Agent.Valid() {
		return false
	}
	if p.AgentService == nil {
		return p.AgentVersion == ""
	}
	svc := p.AgentService
	parts := strings.Split(svc.Executable, `\`)
	return svc.Valid() && svc.Service == serviceproof.Agent && svc.StateRoot == p.Agent.AgentRoot && svc.StartupTrial != nil && *svc.StartupTrial == p.Agent.InstallationID && buildVersion(p.AgentVersion) && p.AgentVersion != "dev" && len(parts) > 1 && parts[len(parts)-2] == p.AgentVersion
}
func (p JourneyPlans) target(kind EffectKind) (string, error) {
	switch kind {
	case InstallUpdater, StartUpdater:
		return p.Updater.Digest()
	case ProtectDatabase:
		if p.Agent != nil {
			return p.Agent.Digest()
		}
	case RegisterAgent, StartAgent:
		if p.AgentService != nil {
			return p.AgentService.Digest()
		}
	}
	return "", ErrState
}
func (s *Store) validPlans(r record) bool {
	p := r.JourneyPlans
	if p == nil {
		return true
	} // readable legacy, never auto-promoted
	if !p.Valid() || p.Updater.StateRoot != s.root || s.config.Profile.Destination == nil {
		return false
	}
	if p.Agent != nil && (!s.matchesAgent(r, *p.Agent) || r.Status.Phase != "paired") {
		return false
	}
	if p.AgentService != nil && !confirmedEffect(r, ProtectDatabase) {
		return false
	}
	for _, effect := range r.NativeEffects {
		hash, e := p.target(effect.Kind)
		if e != nil || hash != effect.TargetSHA256 {
			return false
		}
	}
	return true
}
func samePublicPlan(a, b any) bool {
	x, e := json.Marshal(a)
	y, f := json.Marshal(b)
	return e == nil && f == nil && string(x) == string(y)
}

// BindUpdaterPlan opts a NEW installation into resumable plan binding before
// its first intent. Never upgrade an already attempted/legacy journal in place.
func (s *Store) BindUpdaterPlan(ctx context.Context, p serviceproof.Plan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return e
	}
	if r.JourneyPlans != nil {
		if samePublicPlan(r.JourneyPlans.Updater, p) {
			return nil
		}
		return ErrState
	}
	if r.Status.Phase != "initialized" || r.Status.Interrupted || len(r.NativeEffects) != 0 || s.config.Profile.Destination == nil {
		return ErrState
	}
	r.JourneyPlans = &JourneyPlans{Protocol: journeyPlansProtocol, Updater: p}
	r.Status.Revision++
	return s.save(ctx, r, "updater_plan_bound")
}
func (s *Store) BindAgentPlan(ctx context.Context, p AgentPlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return e
	}
	if r.JourneyPlans == nil {
		return ErrState
	}
	if r.JourneyPlans.Agent != nil {
		if samePublicPlan(*r.JourneyPlans.Agent, p) {
			return nil
		}
		return ErrState
	}
	if r.Status.Interrupted || r.Status.Phase != "paired" || r.Status.Stage != AwaitingDatabase || !r.Status.FirstHeartbeatConfirmed || !confirmedEffect(r, StartUpdater) || pendingEffect(r) || !s.matchesAgent(r, p) {
		return ErrState
	}
	r.JourneyPlans.Agent = &p
	r.Status.Revision++
	return s.save(ctx, r, "agent_plan_bound")
}
func (s *Store) BindAgentServicePlan(ctx context.Context, p serviceproof.Plan, version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return e
	}
	if r.JourneyPlans == nil || r.JourneyPlans.Agent == nil {
		return ErrState
	}
	if r.JourneyPlans.AgentService != nil {
		if samePublicPlan(*r.JourneyPlans.AgentService, p) && r.JourneyPlans.AgentVersion == version {
			return nil
		}
		return ErrState
	}
	if r.Status.Interrupted || r.Status.Stage != DatabaseVerified || !confirmedEffect(r, ProtectDatabase) || pendingEffect(r) {
		return ErrState
	}
	r.JourneyPlans.AgentService = &p
	r.JourneyPlans.AgentVersion = version
	r.Status.Revision++
	return s.save(ctx, r, "agent_service_plan_bound")
}
