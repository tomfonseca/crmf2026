package bootstrap

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/setuppublisher"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// AgentReadinessObservation is deliberately separate from passive serviceproof.
// These assertions require selected signed code, actual process token, a bound
// startup diagnostic and the service's acknowledged central heartbeat. This is
// still a local assertion, NOT a central signed receipt/capture authorization.
type AgentReadinessObservation struct {
	Protocol       string    `json:"protocol"`
	EffectID       uuid.UUID `json:"effect_id"`
	InstallationID uuid.UUID `json:"installation_id"`
	rawprotocol.Identity
	TargetSHA256                 string    `json:"target_sha256"`
	AgentPlanSHA256              string    `json:"agent_plan_sha256"`
	ServiceObservationSHA256     string    `json:"service_observation_sha256"`
	Version                      string    `json:"version"`
	PID                          uint32    `json:"pid"`
	ProcessStamp                 string    `json:"process_stamp"`
	ConfigurationVersion         string    `json:"configuration_version"`
	ServerTime                   time.Time `json:"server_time"`
	PublisherVerified            bool      `json:"publisher_verified"`
	ActualAccountVerified        bool      `json:"actual_account_verified"`
	DatabaseVerified             bool      `json:"database_verified"`
	OriginalIdentity             bool      `json:"original_identity"`
	CentralHeartbeatAcknowledged bool      `json:"central_heartbeat_acknowledged"`
}

func (o AgentReadinessObservation) Digest() (string, error) {
	if o.Protocol != "agent-readiness-observation/v1" || o.EffectID == uuid.Nil || o.InstallationID == uuid.Nil || !o.Identity.Valid() || !CanonicalEffectDigest(o.TargetSHA256) || !CanonicalEffectDigest(o.AgentPlanSHA256) || !CanonicalEffectDigest(o.ServiceObservationSHA256) || !CanonicalEffectDigest(o.ConfigurationVersion) || !buildVersion(o.Version) || o.Version == "dev" || o.PID == 0 || o.ProcessStamp == "" || len(o.ProcessStamp) > 128 || o.ServerTime.IsZero() || o.ServerTime.Location() != time.UTC || !o.PublisherVerified || !o.ActualAccountVerified || !o.DatabaseVerified || !o.OriginalIdentity || !o.CentralHeartbeatAcknowledged {
		return "", ErrState
	}
	raw, _ := json.Marshal(o)
	return digest(raw), nil
}
func runningAgent(o serviceproof.Observation) bool {
	return o.Presence == "present" && o.ConfigurationMatches && o.BinaryMatches && o.State == 4 && o.PID > 0
}

// AgentReadiness inspects ONLY the original pending StartAgent. No Start, Stop,
// key decryption, ERP query, central write, effect resolution or stage advance.
func (s *Store) AgentReadiness(ctx context.Context, id uuid.UUID, p serviceproof.Plan, agent AgentPlan, version string) (result AgentReadinessObservation, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	effect, e := s.serviceIntent(ctx, id, p, &agent, true, false)
	if e != nil {
		return result, e
	}
	if !effect.Attempted || effect.DispatchVersion != 1 || p.Service != serviceproof.Agent || !buildVersion(version) || version == "dev" || filepath.Base(filepath.Dir(p.Executable)) != version {
		return result, ErrUncertain
	}
	signed, e := setuppublisher.AdmitWorker(ctx, p.Executable)
	if e != nil {
		return result, ErrUncertain
	}
	defer func() {
		if signed.Close() != nil {
			result = AgentReadinessObservation{}
			err = ErrUncertain
		}
	}()
	first, e := serviceproof.Observe(ctx, id, p)
	if e != nil || !runningAgent(first) {
		return result, ErrUncertain
	}
	stamp, e := nativeAgentProcess(ctx, first.PID, p.Executable)
	if e != nil {
		return result, ErrUncertain
	}
	confirmation, e := managed.StartupConfirmed(ctx, agent.AgentRoot, agent.InstallationID, *p.StartupTrial, version, first.PID, stamp, s.config.Profile.Identity)
	if e != nil {
		return result, ErrUncertain
	}
	last, e := serviceproof.Observe(ctx, id, p)
	if e != nil || !runningAgent(last) || last.PID != first.PID {
		return result, ErrUncertain
	}
	finalStamp, e := nativeAgentProcess(ctx, last.PID, p.Executable)
	if e != nil || finalStamp != stamp || ctx.Err() != nil {
		return result, ErrUncertain
	}
	serviceHash, e := last.DigestFor(id, p)
	if e != nil {
		return result, ErrUncertain
	}
	agentHash, e := agent.Digest()
	if e != nil {
		return result, ErrUncertain
	}
	result = AgentReadinessObservation{Protocol: "agent-readiness-observation/v1", EffectID: id, InstallationID: agent.InstallationID, Identity: s.config.Profile.Identity, TargetSHA256: effect.TargetSHA256, AgentPlanSHA256: agentHash, ServiceObservationSHA256: serviceHash, Version: version, PID: last.PID, ProcessStamp: stamp, ConfigurationVersion: confirmation.ConfigurationVersion, ServerTime: confirmation.ServerTime, PublisherVerified: true, ActualAccountVerified: true, DatabaseVerified: true, OriginalIdentity: true, CentralHeartbeatAcknowledged: true}
	if _, e = result.Digest(); e != nil {
		return AgentReadinessObservation{}, ErrUncertain
	}
	return result, nil
}
