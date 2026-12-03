package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestBootstrapCapabilitiesRequiresNoStateOrSecret(t *testing.T) {
	var out bytes.Buffer
	if code := managedBootstrap(context.Background(), "bootstrap-capabilities", nil, &out); code != 0 {
		t.Fatalf("capabilities: %d", code)
	}
	var capabilities map[string]any
	if json.Unmarshal(out.Bytes(), &capabilities) != nil || capabilities["pair_input"] != "pipe-v1" || capabilities["heartbeat_protocol"] != "updater-heartbeat/v1" || capabilities["prevalidation_protocol"] != "installer-preflight/v1" || capabilities["native_effect_journal"] != "v1" || capabilities["durable_public_plans"] != "installer-plans/v1" || capabilities["native_effect_dispatch"] != "v1" || capabilities["agent_identity_adoption"] != "in-process-v1" || capabilities["database_test"] != "pipe-v1" || capabilities["native_service_observation"] != "v1" || capabilities["automatic_agent_control"] != false || capabilities["central_contract_required"] != true {
		t.Fatal("incorrect advertised capabilities")
	}
}
func TestBootstrapRejectsSecretBearingArgumentsBeforeOpeningState(t *testing.T) {
	cases := []struct {
		action string
		args   []string
	}{
		{"bootstrap-pair", []string{"--state", "must-not-open", "--input", "pipe-v1", "--code", "ABCD2345"}},
		{"bootstrap-pair", []string{"--state", "must-not-open", "--input", "terminal"}},
		{"bootstrap-pair", []string{"--state", "must-not-open", "--password", "fixture"}},
		{"bootstrap-init", []string{"--state", "must-not-open"}},
		{"bootstrap-advance", []string{"--state", "must-not-open", "--next-stage", "complete"}},
		{"bootstrap-capabilities", []string{"--state", "must-not-open"}},
		{"bootstrap-effect-intent", []string{"--state", "must-not-open", "--kind", "restart", "--target-sha256", "fixture"}},
		{"bootstrap-effect-intent", []string{"--state", "must-not-open", "--kind", "install_updater", "--password", "fixture"}},
		{"bootstrap-effect-resolve", []string{"--state", "must-not-open", "--effect-id", "invalid", "--outcome", "confirmed", "--evidence-sha256", "fixture"}},
		{"bootstrap-effect-resolve", []string{"--state", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111", "--outcome", "timeout", "--evidence-sha256", "fixture"}},
		{"bootstrap-prevalidate", []string{"--origin", "https://fixture.invalid", "--input", "pipe-v1", "--code", "ABCD2345"}},
		{"bootstrap-prevalidate", []string{"--origin", "https://fixture.invalid", "--input", "terminal"}},
		{"bootstrap-prevalidate", []string{"--origin", "http://fixture.invalid", "--input", "pipe-v1"}},
		{"bootstrap-prevalidate", []string{"--origin", "https://fixture.invalid", "--input", "pipe-v1", "--state", "must-not-open"}},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), tc.action, tc.args, &out); code != 2 {
			t.Fatalf("%s: expected usage refusal, got %d", tc.action, code)
		}
		if bytes.Contains(out.Bytes(), []byte("ABCD2345")) {
			t.Fatal("secret echoed")
		}
	}
}
