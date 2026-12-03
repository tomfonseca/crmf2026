package managed

import (
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
)

// Only newly device-bound installations opt into inventory V3. Existing state,
// identities and V2 presence remain byte-compatible and are never migrated here.
func (s *Store) HeartbeatMessage(version, arch string) agentcontrol.Heartbeat {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := agentcontrol.Heartbeat{Schema: 2, AgentVersion: version, Arch: arch, Telemetry: &agentcontrol.Telemetry{}}
	if s.config.ExpectedDeviceID != nil {
		h.Schema = 3
		h.Telemetry.Inventory = &machineinfo.Report{Schema: 1}
	}
	return h
}
