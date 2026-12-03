package bootstrap

import (
	"context"
	"encoding/base64"
	"io"
	"strings"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/setuppublisher"
	"github.com/google/uuid"
)

type serviceExecutor interface {
	Register(context.Context, serviceproof.Plan) error
	Start(context.Context, serviceproof.Plan) error
}

func (s *Store) serviceIntent(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent *AgentPlan, start bool, verifyTarget bool) (Effect, error) {
	r, e := s.load(ctx)
	if e != nil {
		return Effect{}, e
	}
	hash, e := p.Digest()
	if e != nil {
		return Effect{}, ErrState
	}
	kind := InstallUpdater
	if p.Service == serviceproof.Updater {
		if p.StateRoot != s.root || agent != nil {
			return Effect{}, ErrState
		}
		if start {
			kind = StartUpdater
		}
	} else {
		kind = RegisterAgent
		if start {
			kind = StartAgent
		}
		if agent == nil || !s.matchesAgent(r, *agent) || p.StateRoot != agent.AgentRoot || p.StartupTrial == nil || *p.StartupTrial != r.Status.InstallationID {
			return Effect{}, ErrState
		}
		target, _ := agent.Digest()
		confirmed := false
		for _, effect := range r.NativeEffects {
			if effect.Kind == ProtectDatabase && effect.Outcome == "confirmed" && effect.TargetSHA256 == target {
				confirmed = true
			}
		}
		if !confirmed {
			return Effect{}, ErrState
		}
		if verifyTarget {
			public, e := base64.RawURLEncoding.Strict().DecodeString(s.config.PublicKey)
			if e != nil {
				return Effect{}, ErrState
			}
			targetStore, e := managed.Open(ctx, agent.AgentRoot)
			if e != nil {
				return Effect{}, ErrUncertain
			}
			_, e = targetStore.VerifyOriginal(ctx, agent.Profile, agent.InstallationID, r.Status.Identity, public)
			closeErr := targetStore.Close()
			if e != nil || closeErr != nil {
				return Effect{}, ErrUncertain
			}
		}
	}
	for _, effect := range r.NativeEffects {
		// Read-only reconciliation may recheck a previously confirmed original
		// effect (fresh final readiness after UI reopen). Dispatch callers pass
		// verifyTarget=true and STILL require pending + original unclaimed fence.
		if effect.ID == id && effect.Kind == kind && (effect.Outcome == "pending" || !verifyTarget && effect.Outcome == "confirmed") && effect.TargetSHA256 == hash {
			return effect, nil
		}
	}
	return Effect{}, ErrState
}

// RegisterService/StartService perform only the ORIGINAL explicitly journaled
// bootstrap effect. Neither resolves it, replaces a service, enables automatic
// recovery, grants ERP access, or treats SCM Running as agent readiness.
// The empty publisher pin still rejects operational execution; no LAB bypass.
func (s *Store) RegisterService(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent *AgentPlan) error {
	return s.executeService(ctx, id, p, agent, false, nil)
}
func (s *Store) StartService(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent *AgentPlan) error {
	return s.executeService(ctx, id, p, agent, true, nil)
}
func (s *Store) executeService(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent *AgentPlan, start bool, fixture serviceExecutor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	effect, e := s.serviceIntent(ctx, id, p, agent, start, true)
	if e != nil {
		return e
	}
	if effect.Attempted || effect.DispatchVersion != 1 {
		return ErrUncertain
	}
	var guards []io.Closer
	defer func() {
		for i := len(guards) - 1; i >= 0; i-- {
			if guards[i].Close() != nil {
				s.bad = true
			}
		}
	}()
	executor := fixture
	if executor == nil {
		self, e := setuppublisher.AdmitSelf(ctx)
		if e != nil {
			return ErrState
		}
		guards = append(guards, self)
		binary, e := setuppublisher.AdmitWorker(ctx, p.Executable)
		if e != nil {
			return ErrState
		}
		guards = append(guards, binary)
		// Admission above verifies exact primary publisher and keeps the file open.
		// Native preflight additionally checks fixed install layout, code ACL and hash.
		executor = nativeServiceExecutor{}
	}
	if _, e = s.claimEffect(ctx, id, effect.TargetSHA256); e != nil {
		return e
	}
	if start {
		e = executor.Start(ctx, p)
	} else {
		e = executor.Register(ctx, p)
	}
	if e != nil {
		return ErrUncertain
	}
	for i := len(guards) - 1; i >= 0; i-- {
		if guards[i].Close() != nil {
			s.bad = true
			return ErrUncertain
		}
	}
	guards = nil
	return nil
}

// ObserveService is read-only original-effect reconciliation. Even a fully
// matched Running observation keeps publisher/account/DB/readiness flags false.
func (s *Store) ObserveService(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent *AgentPlan, start bool) (serviceproof.Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	effect, e := s.serviceIntent(ctx, id, p, agent, start, false)
	if e != nil {
		return serviceproof.Observation{}, e
	}
	if !effect.Attempted {
		return serviceproof.Observation{}, ErrUncertain
	}
	o, e := serviceproof.Observe(ctx, id, p)
	if e != nil {
		return serviceproof.Observation{}, ErrUncertain
	}
	return o, nil
}
func serviceAccount(p serviceproof.Plan) string {
	if p.Service == serviceproof.Updater {
		return "LocalSystem"
	}
	return `NT SERVICE\CRMFAgent`
}
func serviceExecutableName(p serviceproof.Plan) string {
	if p.Service == serviceproof.Updater {
		return "updater.exe"
	}
	return "agent.exe"
}
func samePath(a, b string) bool { return strings.EqualFold(a, b) }
