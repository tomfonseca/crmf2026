package main

import (
	"bytes"
	"context"
	"testing"
)

func TestInstallerDatabaseTestRejectsSecretAndCommandSelectors(t *testing.T) {
	for _, selector := range []string{"--password", "--code", "--seed", "--token", "--private-key", "--ciphertext", "--command", "--effect-id"} {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), "bootstrap-database-test", []string{"--state", "missing", "--plan", "missing", "--input", "pipe-v1", selector, "synthetic-forbidden-value"}, &out); code != 2 || out.Len() != 0 {
			t.Fatal("secret/command selector accepted or disclosed", selector)
		}
	}
	for _, args := range [][]string{nil, {"--state", "missing", "--plan", "missing"}, {"--state", "missing", "--plan", "missing", "--input", "stdin"}} {
		var out bytes.Buffer
		if code := managedBootstrap(context.Background(), "bootstrap-database-test", args, &out); code != 2 || out.Len() != 0 {
			t.Fatal("unprotected input accepted")
		}
	}
}
