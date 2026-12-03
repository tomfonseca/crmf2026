package managed

import (
	"context"
	"crypto/x509"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
)

// Configuration is an assisted, nonpersisting read using the original protected
// identity/origin. Control-plane time never selects a source business day.
func (s *Store) Configuration(ctx context.Context, roots *x509.CertPool) (agentcontrol.Config, error) {
	return s.observation(ctx, roots, nil)
}

// Heartbeat records one new observation. No retry or pairing fallback. V2 samples
// Windows/disk/spool; other source/version/stream telemetry stays unknown.
func (s *Store) Heartbeat(ctx context.Context, h agentcontrol.Heartbeat, roots *x509.CertPool) (agentcontrol.Config, error) {
	if !h.Valid() {
		return agentcontrol.Config{}, ErrState
	}
	return s.observation(ctx, roots, &h)
}
func (s *Store) observation(ctx context.Context, roots *x509.CertPool, h *agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, identity, e := s.access(ctx, roots)
	if e != nil {
		return agentcontrol.Config{}, ErrState
	}
	api, e := deviceclient.NewOperational(deviceclient.Config{Origin: s.config.Origin, RootCAs: roots}, identity)
	if e != nil {
		return agentcontrol.Config{}, ErrState
	}
	defer api.Close()
	var result agentcontrol.Config
	if h == nil {
		result, e = api.Configuration(ctx, token)
	} else {
		if h.Schema == 2 {
			h.Telemetry = s.sampleTelemetry(ctx)
		}
		if ctx.Err() != nil {
			return agentcontrol.Config{}, ErrState
		}
		result, e = api.Heartbeat(ctx, token, *h)
	}
	if e != nil {
		return agentcontrol.Config{}, ErrState
	}
	return result, nil
}
