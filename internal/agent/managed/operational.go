package managed

import (
	"context"
	"crypto/x509"
	"time"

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
	api, e := deviceclient.NewDeltaOperational(s.deviceConfig(roots), identity)
	if e != nil {
		return agentcontrol.Config{}, ErrState
	}
	defer api.Close()
	var result agentcontrol.Config
	if h == nil {
		result, e = api.Configuration(ctx, token)
	} else {
		interval := time.Duration(s.config.IntervalSeconds) * time.Second
		if h.Schema >= 3 {
			config, ce := api.Configuration(ctx, token)
			if ce != nil {
				return agentcontrol.Config{}, ErrState
			}
			interval = selectQueueInterval(interval, config.HotInterval)
		}
		if h.Schema >= 2 {
			s.sampleHeartbeat(ctx, h, api.HeartbeatSync() || api.HeartbeatSyncV5(), interval, api.HeartbeatSyncV5())
		}
		if ctx.Err() != nil {
			return agentcontrol.Config{}, ErrState
		}
		result, e = api.Heartbeat(ctx, token, *h)
	}
	if e != nil {
		return agentcontrol.Config{}, ErrState
	}
	s.lastConfig = result
	return result, nil
}
