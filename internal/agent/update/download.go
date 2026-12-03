package update

import (
	"context"
	"io"

	"github.com/crmf/crmf/internal/agent/release"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

// Download stages one explicitly selected release using a fresh in-memory device
// session and a client pinned by the caller to the original installation origin.
// It never publishes code, selects a service, refreshes credentials or retries.
// The URLs are canonical origin-relative paths, not authority from the manifest.
func (s *Stager) Download(ctx context.Context, client *deviceclient.DownloadClient, token, descriptorPath, artifactPath, current string) (Staged, error) {
	var zero Staged
	raw, e := client.Descriptor(ctx, token, descriptorPath)
	if e != nil {
		return zero, ErrUncertain
	}
	if !s.downloadCandidate(ctx, raw, current) {
		return zero, ErrUncertain
	}
	var staged Staged
	m, e := release.VerifyDescriptor(raw, s.public, current, "agent", s.config.Architecture)
	if e != nil {
		return zero, ErrUncertain
	}
	e = client.Artifact(ctx, token, artifactPath, m.Size, func(r io.Reader) error {
		var err error
		staged, err = s.Stage(ctx, raw, r, current)
		return err
	})
	if e != nil {
		return zero, ErrUncertain
	}
	return staged, nil
}
func (s *Stager) downloadCandidate(ctx context.Context, raw []byte, current string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ready() || ctx.Err() != nil {
		return false
	}
	m, e := release.VerifyDescriptor(raw, s.public, current, "agent", s.config.Architecture)
	if e != nil || m.Schema != 2 {
		return false
	}
	rows, e := s.records(ctx)
	if e != nil || s.inventory(rows) != nil || len(rows) >= MaxStagedImages {
		return false
	}
	var used int64
	for _, r := range rows {
		used += r.Image.Bytes
		if r.Image.Version == m.Version {
			return false
		}
	}
	return used+m.Size <= MaxStagedBytes
}
