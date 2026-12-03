package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/tenancy"
)

func (c cli) initializeCustody(ctx context.Context, args []string) error {
	if len(args) > 0 && (args[0] == "init-device-signing" || args[0] == "project-device-signing") {
		return c.deviceSigning(ctx, args)
	}
	if len(args) > 0 && (args[0] == "project-auth" || args[0] == "project-tenants") {
		return c.projectCustody(ctx, args)
	}
	refused := errors.New("custody initialization not confirmed; preserve original files and database; inspect before retrying")
	if len(args) == 0 || (args[0] != "init-auth" && args[0] != "init-tenants") {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("custody", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("directory", "", "new private directory")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || !filepath.IsAbs(*directory) {
		return errors.New(usage)
	}
	if c.lookup("APP_ENV") != "production" || ctx.Err() != nil {
		return refused
	}
	operation, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if args[0] == "init-auth" {
		for _, key := range []string{"AUTH_KEY_FILE", "AUTH_KEYVAULT_SECRET_URL", "AUTH_KEY_PROJECTION_FILE", "AUTH_KEY_VERSION", "AUTH_KEY_SHA256"} {
			if c.lookup(key) != "" {
				return refused
			}
		}
		connection := c.lookup("PROVISION_CONTROL_DATABASE_URL")
		if connection == "" {
			return refused
		}
		run := c.initializeKey
		if run == nil {
			run = auth.InitializeProductionKey
		}
		descriptor, err := run(operation, connection, *directory)
		if err != nil {
			return refused
		}
		return json.NewEncoder(c.out).Encode(descriptor)
	}
	for _, key := range []string{"TENANT_KEYVAULT_URL", "TENANT_CREDENTIALS_DIR", "TENANT_VPS_CUSTODY_DIR", "TENANT_VPS_CUSTODY_ID"} {
		if c.lookup(key) != "" {
			return refused
		}
	}
	run := c.initializeTenants
	if run == nil {
		run = tenancy.InitializeNativeCustody
	}
	id, err := run(operation, *directory)
	if err != nil {
		return refused
	}
	return json.NewEncoder(c.out).Encode(struct {
		Directory string `json:"directory"`
		Namespace string `json:"namespace"`
	}{*directory, id.String()})
}
