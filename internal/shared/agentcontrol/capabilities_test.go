package agentcontrol

import "testing"

func TestConfigCapabilitiesRequireExactExplicitRequestDeclaration(t *testing.T) {
	for _, tt := range []struct {
		values []string
		want   bool
	}{
		{nil, false},
		{[]string{""}, false},
		{[]string{EffectivePolicyCapability}, true},
		{[]string{"future-policy-v2"}, false},
		{[]string{"effective-policy-v1, other"}, false},
		{[]string{"EFFECTIVE-POLICY-V1"}, false},
		{[]string{EffectivePolicyCapability, EffectivePolicyCapability}, false},
		{[]string{EffectivePolicyCapability, "other"}, false},
	} {
		if got := ParseConfigCapabilities(tt.values).EffectivePolicy; got != tt.want {
			t.Fatalf("parse %q = %v, want %v", tt.values, got, tt.want)
		}
	}
}
