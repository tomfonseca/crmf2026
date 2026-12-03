package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/google/uuid"
)

func TestCustodyCLIExplicitNewProductionSource(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "new-custody")
	for _, command := range []string{"init-auth", "init-tenants"} {
		t.Run(command, func(t *testing.T) {
			values := map[string]string{"APP_ENV": "production", "PROVISION_CONTROL_DATABASE_URL": "never-echo-connection"}
			var out bytes.Buffer
			called := false
			id := uuid.New()
			c := cli{out: &out, lookup: func(k string) string { return values[k] },
				initializeKey: func(ctx context.Context, connection, path string) (auth.ProductionKeyDescriptor, error) {
					called = true
					if _, ok := ctx.Deadline(); !ok || connection != "never-echo-connection" || path != directory {
						t.Error("wrong privileged inputs")
					}
					return auth.ProductionKeyDescriptor{Version: id.String(), SHA256: strings.Repeat("1", 64), KeyFile: filepath.Join(path, "auth-key.json")}, nil
				},
				initializeTenants: func(ctx context.Context, path string) (uuid.UUID, error) {
					called = true
					if _, ok := ctx.Deadline(); !ok || path != directory {
						t.Error("wrong namespace inputs")
					}
					return id, nil
				},
			}
			args := []string{"custody", command, "--directory", directory}
			if err := c.run(context.Background(), args); err != nil || !called || !strings.Contains(out.String(), id.String()) || strings.Contains(out.String(), "never-echo") {
				t.Fatal("unsafe initialization output")
			}
			values["APP_ENV"] = "development"
			called = false
			if c.run(context.Background(), args) == nil || called {
				t.Fatal("development initialized production custody")
			}
			values["APP_ENV"] = "production"
			for _, source := range map[string][]string{"init-auth": {"AUTH_KEY_FILE", "AUTH_KEYVAULT_SECRET_URL", "AUTH_KEY_PROJECTION_FILE", "AUTH_KEY_VERSION", "AUTH_KEY_SHA256"}, "init-tenants": {"TENANT_KEYVAULT_URL", "TENANT_CREDENTIALS_DIR", "TENANT_VPS_CUSTODY_DIR", "TENANT_VPS_CUSTODY_ID"}}[command] {
				values[source] = "already-pinned"
				called = false
				if c.run(context.Background(), args) == nil || called {
					t.Fatal("existing source accepted")
				}
				delete(values, source)
			}
			called = false
			bad := append(append([]string{}, args...), "--password=never-echo-secret")
			err := c.run(context.Background(), bad)
			if err == nil || called || strings.Contains(err.Error(), "never-echo") {
				t.Fatal("secret flag accepted/echoed")
			}
			c.initializeKey = func(context.Context, string, string) (auth.ProductionKeyDescriptor, error) {
				return auth.ProductionKeyDescriptor{}, errors.New("never-echo-connection")
			}
			c.initializeTenants = func(context.Context, string) (uuid.UUID, error) { return uuid.Nil, errors.New("never-echo-connection") }
			out.Reset()
			err = c.run(context.Background(), args)
			if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "never-echo") {
				t.Fatal("ambiguous write/error leaked or confirmed")
			}
		})
	}
}
