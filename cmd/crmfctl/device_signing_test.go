package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/devicesigning"
)

func TestDeviceCustodyOperatorsRequireExplicitProductionAndNeverRetry(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	source := filepath.Join(t.TempDir(), "original.json")
	recipient := filepath.Join(t.TempDir(), "public.pub")
	values := map[string]string{"APP_ENV": "production", "PROVISION_CONTROL_DATABASE_URL": "postgres://operator@localhost/control"}
	calls := 0
	var output bytes.Buffer
	c := cli{lookup: func(k string) string { return values[k] }, out: &output, initializeDeviceSigning: func(context.Context, string, string, string, string) (devicesigning.Descriptor, error) {
		calls++
		return devicesigning.Descriptor{Version: "public-version"}, nil
	}, projectDeviceSigning: func(context.Context, string, string, string) (devicesigning.Descriptor, error) {
		calls++
		return devicesigning.Descriptor{}, errors.New("secret-marker")
	}}
	args := []string{"custody", "init-device-signing", "--directory", dir, "--recipient-file", recipient, "--recipient-fingerprint", "SHA256:public"}
	if c.run(context.Background(), args) != nil || calls != 1 || !strings.Contains(output.String(), "public-version") {
		t.Fatal("explicit operator not dispatched")
	}
	output.Reset()
	args = []string{"custody", "project-device-signing", "--directory", dir, "--source", source}
	e := c.run(context.Background(), args)
	if e == nil || strings.Contains(e.Error(), "secret-marker") || calls != 2 || output.Len() != 0 {
		t.Fatal("uncertain projection leaked or retried")
	}
	for _, change := range []struct{ k, v string }{{"APP_ENV", "development"}, {"PROVISION_CONTROL_DATABASE_URL", ""}, {"DEVICE_SIGNING_KEY_FILE", "secret-marker"}, {"DEVICE_AUTH_ENABLED", "false"}, {"DEVICE_SIGNING_VERSION", "public-version"}} {
		old := values[change.k]
		values[change.k] = change.v
		if e = c.run(context.Background(), args); e == nil || strings.Contains(e.Error(), "secret-marker") || calls != 2 {
			t.Fatal("unsafe operator dispatched")
		}
		values[change.k] = old
	}
	if e = c.run(context.Background(), append(args, "--seed", "secret-marker")); e == nil || strings.Contains(e.Error(), "secret-marker") || calls != 2 {
		t.Fatal("secret flag accepted or printed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if c.run(ctx, args) == nil || calls != 2 {
		t.Fatal("cancelled operator ran")
	}
}
