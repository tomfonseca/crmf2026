package deviceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync/atomic"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

var (
	ErrOperationalIdentity = errors.New("device observation identity mismatch; inspect original binding")
	ErrOperationalDenied   = errors.New("device observation denied; preserve original identity; no automatic enrollment")
	ErrOperationalLimited  = errors.New("device observation limited; wait for a new observation, no write replay")
)

// OperationalClient is separate from identity, download and raw capabilities.
// Config v1 and heartbeat v1/v2 are observations only; no capture/command/connector authority.
type OperationalClient struct {
	wire            *wire
	identity        rawprotocol.Identity
	delta           bool
	heartbeatSyncV5 atomic.Bool
	heartbeatSync   atomic.Bool
	historyCold     atomic.Bool
}

func NewOperational(config Config, identity rawprotocol.Identity) (*OperationalClient, error) {
	if !identity.Valid() {
		return nil, ErrConfig
	}
	base, e := New(config)
	if e != nil {
		return nil, e
	}
	return &OperationalClient{wire: base.wire, identity: identity}, nil
}

// NewDeltaOperational explicitly opts this capable agent into delta capture policy.
func NewDeltaOperational(config Config, identity rawprotocol.Identity) (*OperationalClient, error) {
	c, e := NewOperational(config, identity)
	if e == nil {
		c.delta = true
	}
	return c, e
}

// HeartbeatSync reports the latest successful authenticated response capability.
func (c *OperationalClient) HeartbeatSyncV5() bool { return c != nil && c.heartbeatSyncV5.Load() }
func (c *OperationalClient) HistoryCold() bool     { return c != nil && c.historyCold.Load() }
func (c *OperationalClient) HeartbeatSync() bool   { return c != nil && c.heartbeatSync.Load() }
func (c *OperationalClient) Close() {
	if c != nil && c.wire != nil {
		c.wire.close()
	}
}
func (c *OperationalClient) Configuration(ctx context.Context, token string) (agentcontrol.Config, error) {
	return c.request(ctx, token, nil)
}

// Heartbeat sends ONE new minimal observation, never retries it. This is not
// installed health, an exact-write receipt or permission to replay any batch.
func (c *OperationalClient) Heartbeat(ctx context.Context, token string, h agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	if !h.Valid() || h.Schema == 4 && !c.HeartbeatSync() || h.Schema == 5 && !c.HeartbeatSyncV5() {
		return agentcontrol.Config{}, agentcontrol.ErrInvalid
	}
	b, e := json.Marshal(h)
	if e != nil {
		return agentcontrol.Config{}, ErrUnavailable
	}
	return c.request(ctx, token, b)
}
func (c *OperationalClient) request(ctx context.Context, token string, body []byte) (agentcontrol.Config, error) {
	var zero agentcontrol.Config
	if c == nil || c.wire == nil || !rawToken(token) || ctx.Err() != nil || c.wire.life.Err() != nil {
		return zero, ErrUnavailable
	}
	w := c.wire
	select {
	case w.slots <- struct{}{}:
		defer func() { <-w.slots }()
	default:
		return zero, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, w.limits.RequestTimeout)
	defer cancel()
	stop := context.AfterFunc(w.life, cancel)
	defer stop()
	method, path := "GET", "/v1/devices/config"
	if body != nil {
		method, path = "POST", "/v1/devices/heartbeat"
	}
	outgoing, e := http.NewRequestWithContext(ctx, method, "https://"+w.host+path, bytes.NewReader(body))
	if e != nil {
		return zero, ErrUnavailable
	}
	outgoing.GetBody = nil
	outgoing.Close = true
	outgoing.Header.Set("Authorization", "Bearer "+token)
	outgoing.Header.Set("Accept", "application/json, application/problem+json")
	outgoing.Header.Set("User-Agent", "CRMF-Device/1")
	// Per-request opt-in works before the first heartbeat and survives neither
	// client downgrade nor another process reusing the same device identity.
	capabilities := agentcontrol.EffectivePolicyCapability
	if c.delta {
		capabilities += "," + agentcontrol.DeltaSyncCapability
	}
	outgoing.Header.Set(agentcontrol.ConfigCapabilitiesHeader, capabilities)
	outgoing.Header.Set(agentcontrol.HeartbeatCapabilitiesHeader, agentcontrol.HeartbeatSyncV5Capability)
	if body != nil {
		outgoing.Header.Set("Content-Type", "application/json")
	}
	var result agentcontrol.Config
	identityMismatch := false
	response, e := w.finish(ctx, outgoing, func(status int, data []byte) bool {
		if status >= 400 {
			return validResponse(path, status, data)
		}
		if status != 200 {
			return false
		}
		var err error
		result, err = agentcontrol.DecodeConfig(data)
		identityMismatch = err == nil && result.Identity != c.identity
		return err == nil && !identityMismatch
	})
	if e != nil {
		if identityMismatch {
			return zero, ErrOperationalIdentity
		}
		return zero, e
	}
	_, re := io.Copy(io.Discard, response.Body)
	ce := response.Body.Close()
	if re != nil || ce != nil {
		return zero, ErrUnavailable
	}
	switch response.StatusCode {
	case 200:
		capabilities := agentcontrol.ParseConfigCapabilities(response.Header.Values(agentcontrol.ConfigCapabilitiesHeader))
		c.heartbeatSync.Store(capabilities.HeartbeatSync)
		c.heartbeatSyncV5.Store(capabilities.HeartbeatSyncV5)
		c.historyCold.Store(capabilities.HistoryCold)
		return result, nil
	case 401, 403:
		return zero, httpFailure{response.StatusCode, ErrOperationalDenied}
	case 429:
		return zero, httpFailure{response.StatusCode, ErrOperationalLimited}
	default:
		return zero, httpFailure{response.StatusCode, ErrUnavailable}
	}
}
