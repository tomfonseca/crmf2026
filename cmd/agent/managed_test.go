package main

import (
	"bytes"
	"context"
	"testing"
)

func TestManagedRejectsSecretFlagsBeforeInput(t *testing.T) {
	for _, args := range [][]string{{"pair", "--state", "unused", "--code", "NOSECRET"}, {"init", "--state", "unused", "--profile", "unused", "--password", "NOSECRET"}, {"transfer-send", "--state", "unused", "--local-id", "unused", "--token", "NOSECRET"}, {"agent-status", "--state", "unused", "unexpected"}, {"service", "--config", "unused"}, {"control-status", "--state", "unused", "--token", "NOSECRET"}, {"heartbeat-once", "--state", "unused", "--password", "NOSECRET"}, {"heartbeat-once", "--state", "unused", "--arch", "amd64"}, {"source-clock", "--state", "unused", "--password", "NOSECRET"}, {"source-clock", "--state", "unused", "--reference-date", "2026-01-01"}, {"source-clock", "--state", "unused", "--timezone", "UTC"}} {
		t.Run(args[0], func(t *testing.T) {
			var out, err bytes.Buffer
			called := false
			code := run(context.Background(), args, &out, &err, dependencies{password: func() ([]byte, error) { called = true; return nil, nil }})
			if code != 2 || called || bytes.Contains(out.Bytes(), []byte("NOSECRET")) || bytes.Contains(err.Bytes(), []byte("NOSECRET")) {
				t.Fatal("unsafe managed arguments")
			}
		})
	}
}
