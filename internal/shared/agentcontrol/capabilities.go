package agentcontrol

import "strings"

const ConfigCapabilitiesHeader = "X-CRMF-Config-Capabilities"

// Separate opt-in: adding an unknown token to the old request/response list
// makes installed strict parsers discard ALL capabilities, including cold.
const HeartbeatCapabilitiesHeader = "X-CRMF-Heartbeat-Capabilities"

func HeartbeatResponseCapabilities(values []string) string {
	if len(values) == 1 && values[0] == HeartbeatSyncV5Capability {
		return HeartbeatSyncCapability + "," + HeartbeatSyncV5Capability
	}
	return HeartbeatSyncCapability
}

const EffectivePolicyCapability = "effective-policy-v1"
const DeltaSyncCapability = "delta-sync-v1"
const HistoryColdCapability = "history-cold-v1"

// ConfigCapabilities is declared on EACH config/heartbeat request, not persisted
// on the device/session. DeltaSync requests extended policy; it is not admission.
type ConfigCapabilities struct {
	EffectivePolicy bool
	DeltaSync       bool
	HeartbeatSyncV5 bool
	HeartbeatSync   bool
	HistoryCold     bool
}

// ParseConfigCapabilities accepts one comma-separated list of known tokens.
// Unknown, empty, duplicate tokens or repeated headers fail closed to legacy.
func ParseConfigCapabilities(values []string) ConfigCapabilities {
	if len(values) != 1 || len(values[0]) > 128 {
		return ConfigCapabilities{}
	}
	var result ConfigCapabilities
	seen := map[string]bool{}
	for _, part := range strings.Split(values[0], ",") {
		token := strings.Trim(part, " \t")
		if seen[token] {
			return ConfigCapabilities{}
		}
		seen[token] = true
		switch token {
		case EffectivePolicyCapability:
			result.EffectivePolicy = true
		case HeartbeatSyncV5Capability:
			result.HeartbeatSyncV5 = true
		case HeartbeatSyncCapability:
			result.HeartbeatSync = true
		case HistoryColdCapability:
			result.HistoryCold = true
		case DeltaSyncCapability:
			result.DeltaSync = true
		default:
			return ConfigCapabilities{}
		}
	}
	return result
}
