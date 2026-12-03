package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/pilotbootstrap"
)

func (c cli) preparePostgres(ctx context.Context, args []string) error {
	refused := errors.New("PostgreSQL preparation not confirmed; preserve original files and inspect before retrying")
	flags := flag.NewFlagSet("postgres prepare", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("directory", "", "NEW private output directory")
	recipient := flags.String("recipient-file", "", "public Ed25519 recipient file")
	fingerprint := flags.String("recipient-fingerprint", "", "pinned public recipient fingerprint")
	if len(args) == 0 || args[0] != "prepare" || flags.Parse(args[1:]) != nil || flags.NArg() != 0 || !filepath.IsAbs(*directory) || !filepath.IsAbs(*recipient) || *fingerprint == "" || c.lookup("APP_ENV") != "production" {
		return refused
	}
	for _, key := range []string{"PGPASSWORD", "POSTGRES_PASSWORD", "CONTROL_DATABASE_URL", "AUTH_DATABASE_URL", "ANALYTICS_DATABASE_URL", "PROVISION_CONTROL_DATABASE_URL", "PROVISION_ANALYTICS_DATABASE_URL"} {
		if c.lookup(key) != "" {
			return refused
		}
	}
	operation, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	result, err := pilotbootstrap.Prepare(operation, *directory, *recipient, *fingerprint)
	if err != nil {
		return refused
	}
	return json.NewEncoder(c.out).Encode(result)
}
