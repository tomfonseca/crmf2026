package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAgentAdoptionCLIRejectsSecretAndImportSelectorsBeforeAccess(t *testing.T) {
	for _, action := range []string{"bootstrap-agent-adopt", "bootstrap-agent-observe"} {
		if !bootstrapAction(action) {
			t.Fatal("missing dispatch")
		}
		base := []string{"--state", "must-not-open", "--plan", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111"}
		if action == "bootstrap-agent-adopt" {
			base = append(base, "--input", "pipe-v1")
		}
		for _, flag := range []string{"--code", "--password", "--private-key", "--seed", "--token", "--ciphertext", "--command"} {
			args := append(append([]string{}, base...), flag, "synthetic-secret-selector")
			var out bytes.Buffer
			if code := managedBootstrap(context.Background(), action, args, &out); code != 2 || out.Len() != 0 {
				t.Fatal("secret/import selector reached state", action, flag, code)
			}
		}
	}
	for _, args := range [][]string{
		{"--state", "must-not-open", "--effect-id", "invalid", "--target-sha256", strings.Repeat("a", 64)},
		{"--state", "must-not-open", "--effect-id", "11111111-1111-4111-8111-111111111111", "--target-sha256", "bad"},
	} {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), "bootstrap-effect-claim", args, &out); code != 2 {
			t.Fatal("invalid dispatch claim opened state", code)
		}
	}
}
