package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestPostgresPreparationRejectsUnsafeCLIWithoutOutput(t *testing.T) {
	for _, args := range [][]string{
		{"postgres", "prepare"}, {"postgres", "prepare", "--directory", filepath.Join(t.TempDir(), "new"), "--recipient-file", "relative.pub", "--recipient-fingerprint", "SHA256:public"},
		{"postgres", "prepare", "--password", "never-echo"},
	} {
		var out bytes.Buffer
		c := cli{lookup: func(string) string { return "production" }, out: &out}
		err := c.run(context.Background(), args)
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "never-echo") {
			t.Fatal("unsafe preparation/secret output")
		}
	}
}
