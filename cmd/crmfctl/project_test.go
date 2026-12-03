package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/tenancy"
	"github.com/google/uuid"
)

func TestProjectionCLISelectionAndRedaction(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "projection")
	source := filepath.Join(t.TempDir(), "master.json")
	id := uuid.New()
	for _, command := range []string{"project-auth", "project-tenants"} {
		t.Run(command, func(t *testing.T) {
			values := map[string]string{"APP_ENV": "production", "PROVISION_CONTROL_DATABASE_URL": "never-print-connection", "TENANT_VPS_CUSTODY_DIR": "native-explicit"}
			var out bytes.Buffer
			calls := 0
			c := cli{out: &out, lookup: func(k string) string { return values[k] }, projectKey: func(ctx context.Context, connection, s, d string) (auth.ProductionKeyDescriptor, error) {
				calls++
				if _, ok := ctx.Deadline(); !ok || connection != "never-print-connection" || s != source || d != directory {
					t.Error("wrong key invocation")
				}
				return auth.ProductionKeyDescriptor{Version: id.String()}, nil
			}, projectTenants: func(ctx context.Context, _ func(string) string, ids []uuid.UUID, d string) (tenancy.ProjectionDescriptor, error) {
				calls++
				if _, ok := ctx.Deadline(); !ok || len(ids) != 1 || ids[0] != id || d != directory {
					t.Error("unbounded tenant selection")
				}
				return tenancy.ProjectionDescriptor{File: d, TenantIDs: ids}, nil
			}}
			args := []string{"custody", command, "--directory", directory}
			if command == "project-auth" {
				args = append(args, "--source", source)
			} else {
				args = append(args, "--tenant-id", id.String())
			}
			if err := c.run(context.Background(), args); err != nil || calls != 1 || !strings.Contains(out.String(), id.String()) || strings.Contains(out.String(), "never-print") {
				t.Fatal("unsafe projection output")
			}
			for _, bad := range [][]string{append(append([]string{}, args...), "--password=never-print-secret"), {"custody", command, "--directory", directory}} {
				before := calls
				err := c.run(context.Background(), bad)
				if err == nil || calls != before || strings.Contains(err.Error(), "never-print") {
					t.Fatal("secret flag/unbounded projection accepted")
				}
			}
			values["APP_ENV"] = "development"
			before := calls
			if c.run(context.Background(), args) == nil || calls != before {
				t.Fatal("development projection accepted")
			}
			values["APP_ENV"] = "production"
			c.projectKey = func(context.Context, string, string, string) (auth.ProductionKeyDescriptor, error) {
				return auth.ProductionKeyDescriptor{}, errors.New("never-print-connection")
			}
			c.projectTenants = func(context.Context, func(string) string, []uuid.UUID, string) (tenancy.ProjectionDescriptor, error) {
				return tenancy.ProjectionDescriptor{}, errors.New("never-print-connection")
			}
			out.Reset()
			err := c.run(context.Background(), args)
			if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "never-print") {
				t.Fatal("uncertain write error leaked/confirmed")
			}
		})
	}
	for _, ids := range [][]string{{id.String(), id.String()}, {uuid.Nil.String()}, {"not-a-uuid"}} {
		args := []string{"custody", "project-tenants", "--directory", directory}
		for _, value := range ids {
			args = append(args, "--tenant-id", value)
		}
		c := cli{lookup: func(string) string { return "production" }, out: &bytes.Buffer{}}
		if c.run(context.Background(), args) == nil {
			t.Fatal("invalid/duplicate UUID accepted")
		}
	}
}
