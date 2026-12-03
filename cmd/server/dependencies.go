package main

import (
	"context"
	"errors"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/crmf/crmf/internal/server/config"
	"github.com/crmf/crmf/internal/server/httpapi"
)

// pilot-dash deliberately has no ingestion/object storage capability. Omitting
// a non-applicable dependency is not a successful fake probe. Foundation keeps
// its actual Blob probe and cannot silently fall back to this profile.
func configuredBlobProbe(cfg config.Config) (httpapi.Probe, error) {
	if cfg.RuntimeProfile == config.ProfilePilotDash || cfg.RuntimeProfile == config.ProfilePilotControl {
		if cfg.BlobConnectionString != "" {
			return nil, errors.New("object storage is not configured in pilot profiles")
		}
		return nil, nil
	}
	if cfg.RuntimeProfile != config.ProfileFoundation {
		return nil, errors.New("invalid runtime profile")
	}
	blob, err := azblob.NewClientFromConnectionString(cfg.BlobConnectionString, nil)
	if err != nil {
		return nil, errors.New("invalid Blob Storage configuration")
	}
	return func(ctx context.Context) error {
		if _, err := blob.ServiceClient().GetProperties(ctx, nil); err != nil {
			return errors.New("configured Blob Storage unavailable")
		}
		return nil
	}, nil
}
