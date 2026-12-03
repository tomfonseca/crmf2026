package main

import (
	"bytes"
	"context"
	"testing"
)

func TestPublicPlanBindingRejectsSecretAndReplaySelectorsBeforeIO(t *testing.T) {
	for _, action := range []string{"bootstrap-plan-bind-updater", "bootstrap-plan-bind-agent", "bootstrap-plan-bind-agent-service"} {
		if !bootstrapAction(action) {
			t.Fatal("missing dispatcher")
		}
		for _, key := range []string{"--password", "--code", "--seed", "--token", "--ciphertext", "--private-key", "--command", "--force", "--reset", "--effect-id"} {
			var out bytes.Buffer
			if code := managedBootstrap(context.Background(), action, []string{"--state", "missing", "--plan", "missing", key, "synthetic-forbidden"}, &out); code != 2 || out.Len() != 0 {
				t.Fatal("untrusted selector accepted/disclosed", action, key)
			}
		}
	}
}
