package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/devicesigning"
)

func (c cli) deviceSigning(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("device signing custody", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("directory", "", "NEW private directory")
	var source, recipient, fingerprint string
	if args[0] == "init-device-signing" {
		flags.StringVar(&recipient, "recipient-file", "", "public SSH recipient file")
		flags.StringVar(&fingerprint, "recipient-fingerprint", "", "expected public fingerprint")
	} else {
		flags.StringVar(&source, "source", "", "original pinned master")
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || !filepath.IsAbs(*directory) {
		return errors.New(usage)
	}
	if ctx.Err() != nil || c.lookup("APP_ENV") != "production" || c.lookup("PROVISION_CONTROL_DATABASE_URL") == "" {
		return devicesigning.ErrUnavailable
	}
	for _, name := range []string{"DEVICE_SIGNING_PROJECTION_FILE", "DEVICE_SIGNING_VERSION", "DEVICE_SIGNING_PUBLIC_SHA256", "DEVICE_SIGNING_KEY", "DEVICE_SIGNING_KEY_FILE", "DEVICE_SIGNING_SEED", "DEVICE_SIGNING_VAULT_URL", "DEVICE_AUTH_ENABLED"} {
		if c.lookup(name) != "" {
			return devicesigning.ErrUnavailable
		}
	}
	operation, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var d devicesigning.Descriptor
	var err error
	if args[0] == "init-device-signing" {
		if !filepath.IsAbs(recipient) || fingerprint == "" {
			return devicesigning.ErrUnavailable
		}
		run := c.initializeDeviceSigning
		if run == nil {
			run = devicesigning.Initialize
		}
		d, err = run(operation, c.lookup("PROVISION_CONTROL_DATABASE_URL"), *directory, recipient, fingerprint)
	} else {
		if !filepath.IsAbs(source) {
			return devicesigning.ErrUnavailable
		}
		run := c.projectDeviceSigning
		if run == nil {
			run = devicesigning.Project
		}
		d, err = run(operation, c.lookup("PROVISION_CONTROL_DATABASE_URL"), source, *directory)
	}
	if err != nil {
		return devicesigning.ErrUnavailable
	}
	return json.NewEncoder(c.out).Encode(d)
}
