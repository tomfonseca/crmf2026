package main

import (
	"bytes"
	"context"
	"testing"
)

func TestServiceWorkRejectsSecretShellAndAccountSelectorsBeforeIO(t *testing.T) {
	for _, action := range []string{"bootstrap-service-register", "bootstrap-service-start", "bootstrap-service-reconcile", "bootstrap-agent-readiness"} {
		if !bootstrapAction(action) {
			t.Fatal("missing dispatcher", action)
		}
		for _, selector := range []string{"--password", "--code", "--private-key", "--seed", "--token", "--ciphertext", "--command", "--account", "--service", "--executable", "--force", "--kill"} {
			var out bytes.Buffer
			args := []string{"--state", "missing", "--plan", "missing", "--effect-id", "11111111-1111-4111-8111-111111111111", selector, "synthetic-forbidden-value"}
			if code := managedBootstrap(context.Background(), action, args, &out); code != 2 || out.Len() != 0 {
				t.Fatal("selector accepted/disclosed", action, selector)
			}
		}
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), action, []string{"--state", "missing", "--plan", "missing", "--effect-id", "00000000-0000-0000-0000-000000000000"}, &out); code != 2 || out.Len() != 0 {
			t.Fatal("nil effect reached state access")
		}
	}
}
