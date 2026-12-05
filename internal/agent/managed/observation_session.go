package managed

import (
	"context"
	"crypto/x509"
	"errors"
	"sync"
	"time"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
)

// ObservationSession reuses a memory-only token, not a new enrollment. Its owner
// must retain the original Store/lease until Close. It neither owns nor closes
// agent state and never persists a token/config sample. It has one loop owner.
type ObservationSession struct {
	mu           sync.Mutex
	owner        *Store
	api          *deviceclient.OperationalClient
	identity     rawprotocol.Identity
	roots        *x509.CertPool
	token        string
	agentVersion string
	interval     time.Duration
	life         context.Context
	cancel       context.CancelFunc
	closed       bool
}

// NewObservations validates original local state without contacting the server.
func (s *Store) NewObservations(ctx context.Context, roots *x509.CertPool) (*ObservationSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" {
		return nil, ErrState
	}
	var pinned *x509.CertPool
	if roots != nil {
		pinned = roots.Clone()
	} else {
		pinned, e = x509.SystemCertPool()
		if e != nil || pinned == nil {
			return nil, ErrState
		}
	}
	api, e := deviceclient.NewDeltaOperational(s.deviceConfig(pinned), state.Identity)
	if e != nil {
		return nil, ErrState
	}
	life, cancel := context.WithCancel(context.Background())
	return &ObservationSession{owner: s, api: api, identity: state.Identity, roots: pinned, interval: time.Duration(s.config.IntervalSeconds) * time.Second, life: life, cancel: cancel}, nil
}
func (o *ObservationSession) fresh(ctx context.Context) (agentcontrol.Config, error) {
	o.owner.mu.Lock()
	token, identity, e := o.owner.access(ctx, o.roots)
	o.owner.mu.Unlock()
	if e != nil {
		return agentcontrol.Config{}, e
	}
	if identity != o.identity {
		return agentcontrol.Config{}, ErrState
	}
	// A lost challenge/token/config response stops. Never repeat an auth POST,
	// generate a key, replace the original binding or fall back to another origin.
	c, e := o.api.Configuration(ctx, token)
	if e != nil {
		return agentcontrol.Config{}, e
	}
	o.token = token
	return c, nil
}

// Observe sends one new heartbeat after a live authenticated config read. An
// expired/denied GET may cause ONE fresh original-key proof plus another safe
// GET; unknown network errors do not. Expiry planning uses only server-reported
// remaining duration, not the Windows wall clock. No heartbeat POST is repeated.
func (o *ObservationSession) Observe(ctx context.Context, h agentcontrol.Heartbeat) (result agentcontrol.Config, err error) {
	defer func() {
		if err != nil {
			o.owner.mu.Lock()
			defer o.owner.mu.Unlock()
			o.owner.recordPresenceFailure(ctx, err)
		}
	}()
	o.mu.Lock()
	defer o.mu.Unlock()
	var zero agentcontrol.Config
	if o.closed || o.life.Err() != nil || !h.Valid() || ctx.Err() != nil {
		return zero, ErrState
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(o.life, cancel)
	defer stop()
	if _, e := o.configuration(ctx); e != nil {
		return zero, e
	}
	if h.Schema >= 2 {
		o.owner.mu.Lock()
		o.owner.sampleHeartbeat(ctx, &h, o.api.HeartbeatSync() || o.api.HeartbeatSyncV5(), o.interval, o.api.HeartbeatSyncV5())
		o.owner.mu.Unlock()
	}
	if ctx.Err() != nil {
		return zero, ErrState
	}
	// Never refresh+repeat a denied/lost heartbeat write.
	c, e := o.api.Heartbeat(ctx, o.token, h)
	if e != nil {
		return zero, e
	}
	o.agentVersion = h.AgentVersion
	o.interval = selectQueueInterval(o.interval, c.HotInterval)
	o.owner.mu.Lock()
	o.owner.lastConfig = c
	o.owner.mu.Unlock()
	return c, nil
}

// QueueInterval is the last valid effective policy seen in a config or heartbeat.
// It is memory-only: restart falls back to the unchanged installation profile.
func (o *ObservationSession) QueueInterval() time.Duration {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.interval
}

// Caller holds o.mu; all reads are safe explicit inspections, not POST retries.
func (o *ObservationSession) configuration(ctx context.Context) (agentcontrol.Config, error) {
	var zero agentcontrol.Config
	o.owner.mu.Lock()
	state, e := o.owner.status(ctx)
	if e == nil && state.Phase == "paired" && state.Identity == o.identity {
		key, password, se := o.owner.secrets()
		clear(key)
		clear(password)
		e = se
	} else {
		e = ErrState
	}
	o.owner.mu.Unlock()
	if e != nil {
		return zero, ErrState
	}
	var c agentcontrol.Config
	if o.token == "" {
		c, e = o.fresh(ctx)
	} else {
		c, e = o.api.Configuration(ctx, o.token)
		if e == nil {
			// A near-expiry sample is still confirmed policy. A subsequent
			// refresh with null policy must not erase this valid interval.
			o.interval = selectQueueInterval(o.interval, c.HotInterval)
		}
		if errors.Is(e, deviceclient.ErrOperationalDenied) || e == nil && c.SessionExpires.Sub(c.ServerTime) <= 2*time.Minute {
			// Force a new proof for denial or server-reported imminent expiry.
			o.owner.invalidateAccess()
			c, e = o.fresh(ctx)
		}
	}
	if e != nil {
		return zero, e
	}
	o.interval = selectQueueInterval(o.interval, c.HotInterval)
	o.owner.mu.Lock()
	o.owner.lastConfig = c
	o.owner.mu.Unlock()
	return c, nil
}

// QueueOnce shares this owner's memory session with presence. No token escapes
// the capability. A fresh authenticated config read precedes the immutable
// prepared-only queue; raw writes themselves are never retried/refreshed.
func (o *ObservationSession) QueueOnce(ctx context.Context) (err error) {
	release, e := o.owner.erpGate.Hot(ctx)
	if e != nil {
		return e
	}
	defer release()
	o.mu.Lock()
	defer o.mu.Unlock()
	started := time.Now()
	ran := false
	defer func() {
		if err != nil && !ran {
			o.owner.recordCycleFailure(context.WithoutCancel(ctx), started, o.interval, err)
		}
	}()
	if o.closed || o.life.Err() != nil || ctx.Err() != nil {
		return ErrState
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(o.life, cancel)
	defer stop()
	if _, e := o.configuration(ctx); e != nil {
		return e
	}
	armed, e := o.owner.hasCycle()
	if e != nil {
		return e
	}
	if armed {
		_, e = o.owner.CycleOnce(ctx, o.roots)
		return e
	}
	o.owner.mu.Lock()
	defer o.owner.mu.Unlock()
	if o.owner.lastConfig.CaptureAuthorized {
		ran = true
		return o.owner.continuous(ctx, o.roots, o.token, o.identity, o.interval)
	}
	return o.owner.queueOnce(ctx, o.roots, func(context.Context) (string, rawprotocol.Identity, error) { return o.token, o.identity, nil })
}

// Run is the periodic presence worker, not extraction scheduling. Context stop
// quiesces Observe before returning. Cadence is a duration, never an ERP date.
// Any unconfirmed operation or report failure stops; no automatic write replay.
// The SCM service shares this session through Observe and QueueOnce in its own
// single-owner dual-cadence loop; it does not start a second Run loop.
func (o *ObservationSession) Run(ctx context.Context, h agentcontrol.Heartbeat, report func(agentcontrol.Config) error) error {
	for {
		c, e := o.Observe(ctx, h)
		if e != nil {
			return e
		}
		if report != nil {
			if e = report(c); e != nil {
				return e
			}
		}
		timer := time.NewTimer(time.Duration(c.HeartbeatInterval) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-o.life.Done():
			timer.Stop()
			return ErrState
		case <-timer.C:
		}
	}
}

// Close cancels active auth/config/body work before waiting for its owner lock.
// Native DPAPI/storage calls retain their platform cancellation limitations.
func (o *ObservationSession) Close() {
	o.cancel()
	o.api.Close()
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed = true
	o.token = ""
}
