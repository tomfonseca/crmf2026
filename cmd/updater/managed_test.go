package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestUpdaterManagedRejectsSecretsAndInvalidArguments(t *testing.T) {
	for _, action := range []string{"init", "status", "stage-release", "publish-release", "confirm-published", "prepare", "apply", "rollback", "reconcile"} {
		for _, flag := range []string{"--password", "--token", "--pairing-code", "--public-key", "--insecure", "--retry"} {
			var out bytes.Buffer
			if code := managedUpdate(context.Background(), action, []string{"--state", "unused", flag, "DO_NOT_ECHO"}, &out); code != 2 || out.Len() != 0 || strings.Contains(out.String(), "DO_NOT_ECHO") {
				t.Fatal("unsafe option accepted", action, flag)
			}
		}
	}
	for _, test := range []struct {
		action string
		args   []string
	}{{"status", nil}, {"init", []string{"--state", "unused"}}, {"stage-release", []string{"--state", "unused", "--manifest", "unused"}}, {"prepare", []string{"--state", "unused", "--id", "not-a-uuid"}}, {"publish-release", []string{"--state", "unused", "--id", "00000000-0000-0000-0000-000000000000"}}} {
		var out bytes.Buffer
		if managedUpdate(context.Background(), test.action, test.args, &out) != 2 || out.Len() != 0 {
			t.Fatal("malformed command accepted", test.action)
		}
	}
}
func TestUpdaterManagedDefaultBuildHasNoSigningRootOrSideEffects(t *testing.T) {
	if releasePublicKey != "" {
		t.Skip("trusted release build supplies an admission root")
	}
	for _, action := range []string{"status", "apply", "rollback", "reconcile"} {
		var out bytes.Buffer
		if managedUpdate(context.Background(), action, []string{"--state", t.TempDir()}, &out) != 1 || out.Len() != 0 {
			t.Fatal("unsigned development build exposed privileged operation")
		}
	}
}
