package agentcontrol

const ConfigCapabilitiesHeader = "X-CRMF-Config-Capabilities"
const EffectivePolicyCapability = "effective-policy-v1"

// ConfigCapabilities is declared on EACH config/heartbeat request. It is not
// persisted on the device/session and never grants capture or upload authority.
type ConfigCapabilities struct {
	EffectivePolicy bool
}

// ParseConfigCapabilities fails closed to legacy format on unknown, repeated or
// ambiguous declarations. Future capabilities need an explicitly defined syntax.
func ParseConfigCapabilities(values []string) ConfigCapabilities {
	return ConfigCapabilities{EffectivePolicy: len(values) == 1 && values[0] == EffectivePolicyCapability}
}
