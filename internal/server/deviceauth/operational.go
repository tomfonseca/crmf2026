package deviceauth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"time"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/jackc/pgx/v5"
)

// Configuration returns legacy observation-only policy and a PostgreSQL clock
// sample. Delta capture requires explicit per-request capability negotiation.
func (s *Service) Configuration(ctx context.Context, token string) (agentcontrol.Config, error) {
	return s.ConfigurationWithCapabilities(ctx, token, agentcontrol.ConfigCapabilities{})
}

// ConfigurationWithCapabilities only extends the response on explicit opt-in.
func (s *Service) ConfigurationWithCapabilities(ctx context.Context, token string, capabilities agentcontrol.ConfigCapabilities) (agentcontrol.Config, error) {
	return s.operational(ctx, token, nil, capabilities)
}

// Heartbeat stores minimal presence/version/architecture only. Sixty-second
// database cadence is checked under the original live binding lock. A lost
// response is not permission to replay the POST or claim a specific receipt.
func (s *Service) Heartbeat(ctx context.Context, token string, h agentcontrol.Heartbeat) (agentcontrol.Config, error) {
	return s.HeartbeatWithCapabilities(ctx, token, h, agentcontrol.ConfigCapabilities{})
}

// HeartbeatWithCapabilities negotiates only this response, not future requests.
func (s *Service) HeartbeatWithCapabilities(ctx context.Context, token string, h agentcontrol.Heartbeat, capabilities agentcontrol.ConfigCapabilities) (agentcontrol.Config, error) {
	if !h.Valid() {
		return agentcontrol.Config{}, agentcontrol.ErrInvalid
	}
	return s.operational(ctx, token, &h, capabilities)
}
func (s *Service) operational(ctx context.Context, token string, h *agentcontrol.Heartbeat, capabilities agentcontrol.ConfigCapabilities) (agentcontrol.Config, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result agentcontrol.Config
	_, e := s.WithSession(ctx, token, func(tx pgx.Tx, p Principal) error {
		if h != nil {
			tag, e := tx.Exec(ctx, `UPDATE core.devices SET agent_version=$2,arch=$3,
    last_heartbeat_at=clock_timestamp(),updated_at=clock_timestamp()
    WHERE id=$1 AND (last_heartbeat_at IS NULL OR last_heartbeat_at<=clock_timestamp()-interval '60 seconds')`, p.DeviceID(), h.AgentVersion, h.Arch)
			if e != nil {
				return ErrUnavailable
			}
			if tag.RowsAffected() != 1 {
				return ErrRate
			}
			var telemetry any
			if h.Schema == 2 || h.Schema == 3 {
				b, e := json.Marshal(h.Telemetry)
				if e != nil {
					return ErrUnavailable
				}
				telemetry = string(b)
			}
			if _, e = tx.Exec(ctx, `INSERT INTO core.device_observations(device_id,heartbeat_at,schema_version,telemetry)
             SELECT id,last_heartbeat_at,$2,$3::jsonb FROM core.devices WHERE id=$1
             ON CONFLICT(device_id) DO UPDATE SET heartbeat_at=excluded.heartbeat_at,
             schema_version=excluded.schema_version,telemetry=excluded.telemetry`, p.DeviceID(), h.Schema, telemetry); e != nil {
				return ErrUnavailable
			}
		}
		var policy *app.DevicePolicySnapshot
		var interval *int
		var e error
		if capabilities.EffectivePolicy || capabilities.DeltaSync {
			policy, e = app.DevicePolicy(ctx, tx, p.TenantID())
			if policy != nil {
				interval = &policy.IntervalSeconds
			}
		} else {
			// Keep the original policy query and wire format for installed v1.
			interval, e = app.DeviceConfiguredInterval(ctx, tx, p.TenantID())
		}
		if e != nil {
			return ErrUnavailable
		}
		digest := sha256.Sum256([]byte(token))
		var now, expiry time.Time
		e = tx.QueryRow(ctx, `SELECT clock_timestamp(),expires_at FROM core.device_sessions
   WHERE device_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp()`, p.DeviceID(), digest[:]).Scan(&now, &expiry)
		if e != nil {
			return ErrUnavailable
		}
		result = agentcontrol.Config{Schema: 1, Identity: rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()}, ServerTime: now.UTC(), SessionExpires: expiry.UTC(), HotInterval: interval, HeartbeatInterval: 60, Commands: []string{}}
		if policy != nil {
			result.HistoryFrom = &policy.HistoryFrom
			result.Realtime = &policy.Realtime
		}
		if capabilities.DeltaSync && policy != nil && os.Getenv("CRMF_DELTA_SYNC_ENABLED") == "1" {
			result.CaptureAuthorized, e = app.DeviceDeltaCaptureAuthorized(ctx, tx, p.TenantID(), p.StoreID(), p.DeviceID())
			if e != nil {
				return ErrUnavailable
			}
		}
		result.Version = result.Digest()
		if !result.Valid() {
			return ErrUnavailable
		}
		return nil
	})
	if e != nil {
		return agentcontrol.Config{}, e
	}
	return result, nil
}
