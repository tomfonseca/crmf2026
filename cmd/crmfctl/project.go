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
	"github.com/google/uuid"
)

func (c cli) projectCustody(ctx context.Context, args []string) error {
	refused := errors.New("projection not confirmed; preserve original custody and inspect output before retrying")
	flags := flag.NewFlagSet("custody projection", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("directory", "", "NEW private runtime directory")
	var source string
	var ids []uuid.UUID
	if args[0] == "project-auth" {
		flags.StringVar(&source, "source", "", "original pinned native master file")
	} else {
		flags.Func("tenant-id", "explicit canonical tenant UUID; repeat at most 100 times", func(value string) error {
			id, err := uuid.Parse(value)
			if err != nil || id == uuid.Nil || id.String() != value || len(ids) >= 100 {
				return refused
			}
			for _, existing := range ids {
				if existing == id {
					return refused
				}
			}
			ids = append(ids, id)
			return nil
		})
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || !filepath.IsAbs(*directory) {
		return errors.New(usage)
	}
	if ctx.Err() != nil || c.lookup("APP_ENV") != "production" {
		return refused
	}
	connection := c.lookup("PROVISION_CONTROL_DATABASE_URL")
	if connection == "" {
		return refused
	}
	operation, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if args[0] == "project-auth" {
		if !filepath.IsAbs(source) || c.lookup("AUTH_KEY_FILE") != "" || c.lookup("AUTH_KEYVAULT_SECRET_URL") != "" {
			return refused
		}
		run := c.projectKey
		if run == nil {
			run = auth.ProjectProductionKey
		}
		descriptor, err := run(operation, connection, source, *directory)
		if err != nil {
			return refused
		}
		return json.NewEncoder(c.out).Encode(descriptor)
	}
	if len(ids) == 0 || c.lookup("TENANT_VPS_CUSTODY_DIR") == "" {
		return refused
	}
	run := c.projectTenants
	if run == nil {
		run = projectTenantCredentials
	}
	descriptor, err := run(operation, c.lookup, ids, *directory)
	if err != nil {
		return refused
	}
	return json.NewEncoder(c.out).Encode(descriptor)
}
func projectTenantCredentials(ctx context.Context, lookup func(string) string, ids []uuid.UUID, directory string) (tenancy.ProjectionDescriptor, error) {
	if lookup("APP_ENV") != "production" || lookup("TENANT_VPS_CUSTODY_DIR") == "" {
		return tenancy.ProjectionDescriptor{}, tenancy.ErrInvalid
	}
	credentials, err := tenancy.CredentialsFromEnvironment(lookup)
	if err != nil {
		return tenancy.ProjectionDescriptor{}, err
	}
	source, ok := credentials.(*tenancy.NativeFiles)
	if !ok {
		return tenancy.ProjectionDescriptor{}, tenancy.ErrInvalid
	}
	return tenancy.ProjectNativeCredentials(ctx, lookup("PROVISION_CONTROL_DATABASE_URL"), source, ids, directory)
}
