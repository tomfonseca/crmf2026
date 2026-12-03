package bootstrap

import (
	"github.com/crmf/crmf/internal/installer/serviceproof"
)

// ServiceWorkPlan is public metadata for the admitted worker, never a command,
// account selector, capture instruction or password container.
type ServiceWorkPlan struct {
	Protocol string            `json:"protocol"`
	Kind     EffectKind        `json:"kind"`
	Service  serviceproof.Plan `json:"service"`
	Agent    *AgentPlan        `json:"agent,omitempty"`
	Version  string            `json:"version,omitempty"`
}

func (p ServiceWorkPlan) Valid() bool {
	if p.Protocol != "bootstrap-service-work/v1" || !p.Service.Valid() {
		return false
	}
	if p.Service.Service == serviceproof.Updater {
		return (p.Kind == InstallUpdater || p.Kind == StartUpdater) && p.Agent == nil && p.Version == ""
	}
	return (p.Kind == RegisterAgent || p.Kind == StartAgent) && p.Agent != nil && p.Agent.Valid() && p.Service.StateRoot == p.Agent.AgentRoot && p.Service.StartupTrial != nil && *p.Service.StartupTrial == p.Agent.InstallationID && buildVersion(p.Version) && p.Version != "dev"
}
func DecodeServiceWorkPlan(raw []byte) (ServiceWorkPlan, error) {
	var p ServiceWorkPlan
	if decode(raw, &p, 8192) != nil || !p.Valid() {
		return ServiceWorkPlan{}, ErrState
	}
	return p, nil
}
