package agentcontrol

import "strings"

const ConfigCapabilitiesHeader = "X-CRMF-Config-Capabilities"
const EffectivePolicyCapability = "effective-policy-v1"
const DeltaSyncCapability = "delta-sync-v1"
const HistoryColdCapability = "history-cold-v1"

// ConfigCapabilities is declared on EACH config/heartbeat request, not persisted
// on the device/session. DeltaSync requests extended policy; it is not admission.
type ConfigCapabilities struct {
	EffectivePolicy bool
	DeltaSync       bool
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
