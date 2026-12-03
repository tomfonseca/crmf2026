// Package journey composes original bootstrap effects into the approved GUI
// journey. No arbitrary command, capture, updater-driven agent control or retry.
package journey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/installer/journeywire"
	"github.com/crmf/crmf/internal/installer/serviceproof"
	"github.com/crmf/crmf/internal/installer/worklease"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/updater/bootstrap"
)

var ErrJourney = errors.New("installation step unconfirmed; preserve original operation and identity")

// Config comes from the admitted protected package, never editable GUI fields.
// Fixed native layout and publisher checks are independently enforced at ingress.
type Config struct {
	Protocol  string            `json:"protocol"`
	Origin    string            `json:"origin"`
	Version   string            `json:"version"`
	ActorRoot string            `json:"actor_root"`
	Updater   serviceproof.Plan `json:"updater"`
	Agent     serviceproof.Plan `json:"agent"`
	MSI       string            `json:"msi"`
	MSISHA256 string            `json:"msi_sha256"`
}

func (c Config) Valid() bool {
	if c.Protocol != "installer-package/v1" || !installprotocol.ValidVersion(c.Version) || c.Version == "dev" || !c.Updater.Valid() || !c.Agent.Valid() || c.Updater.Service != serviceproof.Updater || c.Agent.Service != serviceproof.Agent || c.Agent.StartupTrial != nil || c.ActorRoot == "" || c.MSI == "" || !bootstrap.CanonicalEffectDigest(c.MSISHA256) {
		return false
	}
	client, e := deviceclient.New(deviceclient.Config{Origin: c.Origin})
	if e != nil {
		return false
	}
	client.Close()
	return true
}

type Executor struct{ config Config }

func New(c Config) (*Executor, error) {
	if !c.Valid() {
		return nil, ErrJourney
	}
	return &Executor{c}, nil
}

// Run is synchronous. Caller holds admitted binary/namespace guards through
// this return and stdout completion. Secret memory is owned/cleared by ingress.
func (x *Executor) Run(ctx context.Context, r journeywire.Request, secret []byte) (out journeywire.Snapshot, err error) {
	if !r.Valid() || (r.Operation.SecretPurpose() != 0) != (len(secret) > 0) {
		return out, ErrJourney
	}
	c := x.config
	// Nonconsuming prevalidation precedes identity/actor namespace creation.
	if r.Operation == journeywire.Prevalidate {
		if _, e := x.Fresh(); e != nil {
			return out, ErrJourney
		}
		client, e := deviceclient.New(deviceclient.Config{Origin: c.Origin})
		if e != nil {
			return out, ErrJourney
		}
		defer client.Close()
		destination, e := client.PrevalidateInstallation(ctx, string(secret))
		if e != nil {
			return out, ErrJourney
		}
		return destinationSnapshot(destination, "Destination", journeywire.ConfirmDestination), nil
	}
	if r.Operation == journeywire.ConfirmDestination {
		if _, e := x.Fresh(); e != nil {
			return out, ErrJourney
		}
		if r.Destination == nil || !r.Destination.Valid() {
			return out, ErrJourney
		}
		return destinationSnapshot(*r.Destination, "Identities", journeywire.PrepareIdentities), nil
	}
	var owner *worklease.Lease
	if r.Operation == journeywire.PrepareIdentities {
		if _, e := x.Fresh(); e != nil {
			return out, ErrJourney
		}
		// Permanent actor admission BEFORE the one-shot files-only MSI. A
		// partial package attempt without bootstrap state is never replayed.
		owner, err = worklease.Create(c.ActorRoot)
	} else {
		owner, err = worklease.Open(c.ActorRoot)
		if err != nil && r.Operation == journeywire.Inspect {
			// A fresh UI may show Code ONLY after native ingress positively established
			// no actor/bootstrap/agent/service/package attempt. Absence here is no proof.
			return out, ErrJourney
		}
	}
	if err != nil {
		return out, ErrJourney
	}
	defer func() {
		if owner.Close() != nil {
			out = journeywire.Snapshot{}
			err = ErrJourney
		}
	}()
	packageBytes, _ := json.Marshal(c)
	packageDigest := sha256.Sum256(packageBytes)
	if err = owner.BindPackage(hex.EncodeToString(packageDigest[:]), r.Operation == journeywire.PrepareIdentities); err != nil {
		return out, ErrJourney
	}
	if r.Operation != journeywire.Inspect {
		if _, err = owner.Begin(r.Operation); err != nil {
			return out, ErrJourney
		}
		defer func() {
			if owner.Finish() != nil {
				out = journeywire.Snapshot{}
				err = ErrJourney
			}
		}()
	}
	var s *bootstrap.Store
	if r.Operation == journeywire.PrepareIdentities {
		if err = x.installPackage(ctx); err != nil {
			return out, ErrJourney
		}
		if err = x.packageFiles(); err != nil {
			return out, ErrJourney
		}
		d := r.Destination
		s, err = bootstrap.Create(ctx, c.Updater.StateRoot, bootstrap.Profile{Origin: c.Origin, Identity: d.Identity, Destination: d})
		if err == nil {
			err = s.BindUpdaterPlan(ctx, c.Updater)
		}
	} else {
		s, err = bootstrap.Open(ctx, c.Updater.StateRoot)
	}
	if err != nil {
		if s != nil {
			_ = s.Close()
		}
		return out, ErrJourney
	}
	// Store is deliberately released around DB diagnostics and startup waits;
	// the SEPARATE actor owner remains locked across those gaps.
	defer func() {
		if s != nil && s.Close() != nil {
			out = journeywire.Snapshot{}
			err = ErrJourney
		}
	}()
	view, err := s.Inspect(ctx)
	if err != nil {
		return out, ErrJourney
	}
	if view.JourneyPlans == nil || view.Destination == nil {
		return out, ErrJourney
	}
	if r.Operation == journeywire.Inspect {
		return snapshot(view), nil
	}
	expected := snapshot(view)
	if r.Operation != expected.Next && r.Operation != journeywire.PrepareIdentities && r.Operation != journeywire.Pause && r.Operation != journeywire.Resume && !(r.Operation == journeywire.TestDatabase && expected.Phase == "Database") {
		return out, ErrJourney
	}
	switch r.Operation {
	case journeywire.PrepareIdentities:
	case journeywire.InstallUpdater:
		err = x.service(ctx, s, view, bootstrap.InstallUpdater)
	case journeywire.Pair:
		_, err = s.Pair(ctx, string(secret), nil)
	case journeywire.StartUpdater:
		err = x.service(ctx, s, view, bootstrap.StartUpdater)
	case journeywire.ObserveUpdater:
		// No network POST here. The service's ORIGINAL updater receipt and SCM
		// postcondition must both exist before resolving StartUpdater.
		effect := pending(view, bootstrap.StartUpdater)
		if effect == nil || !view.FirstHeartbeatConfirmed {
			return snapshot(view), nil
		}
		observed, e := s.ObserveService(ctx, effect.ID, view.JourneyPlans.Updater, nil, true)
		if e != nil || !running(observed) {
			return snapshot(view), nil
		}
		digest, e := observed.DigestFor(effect.ID, view.JourneyPlans.Updater)
		if e != nil {
			return out, ErrJourney
		}
		err = s.ResolveEffect(ctx, effect.ID, "confirmed", digest)
	case journeywire.TestDatabase, journeywire.ProtectAgent:
		var plan bootstrap.AgentPlan
		plan, err = x.agentPlan(view, r.Database)
		if err != nil {
			return out, ErrJourney
		}
		public, e := s.DatabaseConfiguration(ctx, plan)
		if e != nil {
			return out, ErrJourney
		}
		if s.Close() != nil {
			s = nil
			return out, ErrJourney
		}
		s = nil
		testCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		_, err = source.Diagnose(testCtx, public, secret)
		cancel()
		if err != nil {
			return out, ErrJourney
		}
		s, err = bootstrap.Open(ctx, c.Updater.StateRoot)
		if err != nil {
			return out, ErrJourney
		}
		if _, err = s.DatabaseConfiguration(ctx, plan); err != nil {
			return out, ErrJourney
		}
		if err = s.BindAgentPlan(ctx, plan); err != nil {
			return out, ErrJourney
		}
		if r.Operation == journeywire.TestDatabase {
			view, err = s.Inspect(ctx)
			if err != nil {
				return out, ErrJourney
			}
			out = snapshot(view)
			out.DatabaseReachable = true
			return out, nil
		}
		var hash string
		hash, err = plan.Digest()
		if err != nil {
			return out, ErrJourney
		}
		effect, e := s.BeginEffect(ctx, bootstrap.ProtectDatabase, hash)
		if e != nil {
			return out, ErrJourney
		}
		observation, e := s.AdoptAgent(ctx, effect.ID, plan, secret)
		if e != nil {
			return out, ErrJourney
		}
		hash, e = observation.Digest()
		if e != nil {
			return out, ErrJourney
		}
		if err = s.ResolveEffect(ctx, effect.ID, "confirmed", hash); err == nil {
			_, err = s.Advance(ctx, bootstrap.AwaitingDatabase, bootstrap.DatabaseVerified)
		}
	case journeywire.RegisterAgent:
		p := c.Agent
		p.StartupTrial = &view.InstallationID
		if err = s.BindAgentServicePlan(ctx, p, c.Version); err != nil {
			return out, ErrJourney
		}
		view, err = s.Inspect(ctx)
		if err != nil {
			return out, ErrJourney
		}
		if err = x.service(ctx, s, view, bootstrap.RegisterAgent); err == nil {
			_, err = s.Advance(ctx, bootstrap.DatabaseVerified, bootstrap.AgentRegistered)
		}
	case journeywire.StartAgent:
		err = x.service(ctx, s, view, bootstrap.StartAgent)
	case journeywire.Verify:
		effect := pending(view, bootstrap.StartAgent)
		if effect == nil {
			for _, old := range view.NativeEffects {
				if old.Kind == bootstrap.StartAgent && old.Outcome == "confirmed" {
					copy := old
					effect = &copy
				}
			}
		}
		if effect == nil || view.JourneyPlans.Agent == nil || view.JourneyPlans.AgentService == nil {
			return out, ErrJourney
		}
		proof, e := s.AgentReadiness(ctx, effect.ID, *view.JourneyPlans.AgentService, *view.JourneyPlans.Agent, c.Version)
		if e != nil {
			return snapshot(view), nil
		}
		hash, e := proof.Digest()
		if e != nil {
			return out, ErrJourney
		}
		if effect.Outcome == "pending" {
			if err = s.ResolveEffect(ctx, effect.ID, "confirmed", hash); err != nil {
				return out, ErrJourney
			}
		}
		if view.Stage == bootstrap.AgentRegistered {
			if _, err = s.Advance(ctx, bootstrap.AgentRegistered, bootstrap.Complete); err != nil {
				return out, ErrJourney
			}
		}
		view, err = s.Inspect(ctx)
		if err != nil {
			return out, ErrJourney
		}
		out = snapshot(view)
		// Fresh actual-process proof AND receipt for complete, never journal alone.
		if view.Stage == bootstrap.Complete && view.AcknowledgedStage == bootstrap.Complete && view.LastReceipt != nil {
			out.Phase = "Complete"
			out.Next = journeywire.Inspect
			out.ActualAccountVerified = true
			out.AgentPresenceConfirmed = true
		}
		return out, nil
	case journeywire.Pause:
		if view.Phase != "paired" || view.Stage == bootstrap.Complete {
			out = snapshot(view)
			out.Phase = "Interrupted"
			out.Next = journeywire.Resume
			return out, nil
		}
		_, err = s.Interrupt(ctx, true)
	case journeywire.Resume:
		// Acquiring the ORIGINAL actor lease above proved executor quiescence.
		// Reconcile only; consumed effects are NEVER dispatched on resume.
		if view.Interrupted {
			if _, err = s.Interrupt(ctx, false); err != nil {
				return out, ErrJourney
			}
		}
		if view.Phase == "pair_attempted" {
			_, err = s.RecoverPair(ctx, nil)
		} else if hasPending(view) {
			if pending(view, bootstrap.StartAgent) == nil {
				err = x.reconcile(ctx, s, view)
			}
		} else if view.Stage == bootstrap.AwaitingDatabase && confirmed(view, bootstrap.ProtectDatabase) {
			_, err = s.Advance(ctx, bootstrap.AwaitingDatabase, bootstrap.DatabaseVerified)
		} else if view.Stage == bootstrap.DatabaseVerified && confirmed(view, bootstrap.RegisterAgent) {
			_, err = s.Advance(ctx, bootstrap.DatabaseVerified, bootstrap.AgentRegistered)
		} else if view.Stage == bootstrap.AgentRegistered && confirmed(view, bootstrap.StartAgent) {
			_, err = s.Advance(ctx, bootstrap.AgentRegistered, bootstrap.Complete)
		}
	default:
		return out, ErrJourney
	}
	if err != nil {
		return out, ErrJourney
	}
	view, err = s.Inspect(ctx)
	if err != nil {
		return out, ErrJourney
	}
	return snapshot(view), nil
}
func destinationSnapshot(d installprotocol.Destination, phase string, next journeywire.Operation) journeywire.Snapshot {
	return journeywire.Snapshot{Protocol: journeywire.Protocol, Phase: phase, Next: next, Device: d.DeviceID, Tenant: d.TenantID, Store: d.StoreID, SourceStore: d.SourceStore, TenantLabel: d.NetworkName, StoreLabel: d.StoreName, Destination: &d}
}
func confirmed(v bootstrap.Inspection, k bootstrap.EffectKind) bool {
	for _, e := range v.NativeEffects {
		if e.Kind == k && e.Outcome == "confirmed" {
			return true
		}
	}
	return false
}
func pending(v bootstrap.Inspection, k bootstrap.EffectKind) *bootstrap.Effect {
	for _, e := range v.NativeEffects {
		if e.Kind == k && e.Outcome == "pending" {
			return &e
		}
	}
	return nil
}
func hasPending(v bootstrap.Inspection) bool {
	for _, e := range v.NativeEffects {
		if e.Outcome == "pending" {
			return true
		}
	}
	return false
}
func snapshot(v bootstrap.Inspection) journeywire.Snapshot {
	if v.Destination == nil {
		return journeywire.Snapshot{Protocol: journeywire.Protocol, Phase: "Uncertain", Next: journeywire.Inspect}
	}
	out := destinationSnapshot(*v.Destination, "Updater", journeywire.InstallUpdater)
	out.UpdaterReceipt = v.FirstHeartbeatConfirmed
	out.DatabaseReachable = confirmed(v, bootstrap.ProtectDatabase)
	if v.Interrupted {
		out.Phase = "Interrupted"
		out.Next = journeywire.Resume
		return out
	}
	if pending(v, bootstrap.StartUpdater) != nil {
		out.Phase = "Receipt"
		out.Next = journeywire.ObserveUpdater
		return out
	}
	if pending(v, bootstrap.StartAgent) != nil {
		out.Phase = "Readiness"
		out.Next = journeywire.Verify
		return out
	}
	if hasPending(v) || v.Phase == "pair_attempted" || v.Stage == bootstrap.AwaitingDatabase && confirmed(v, bootstrap.ProtectDatabase) || v.Stage == bootstrap.DatabaseVerified && confirmed(v, bootstrap.RegisterAgent) || v.Stage == bootstrap.AgentRegistered && confirmed(v, bootstrap.StartAgent) {
		out.Phase = "Interrupted"
		out.Next = journeywire.Resume
		return out
	}
	if !confirmed(v, bootstrap.InstallUpdater) {
		return out
	}
	if v.Phase != "paired" {
		out.Next = journeywire.Pair
		return out
	}
	if !confirmed(v, bootstrap.StartUpdater) {
		out.Next = journeywire.StartUpdater
		return out
	}
	if !out.UpdaterReceipt {
		out.Phase = "Receipt"
		out.Next = journeywire.ObserveUpdater
		return out
	}
	if v.Stage == bootstrap.AwaitingDatabase {
		out.Phase = "Database"
		out.Next = journeywire.ProtectAgent
		return out
	}
	if v.Stage == bootstrap.DatabaseVerified {
		out.Phase = "Agent"
		out.Next = journeywire.RegisterAgent
		return out
	}
	if v.Stage == bootstrap.AgentRegistered {
		out.Phase = "Agent"
		out.Next = journeywire.StartAgent
		return out
	}
	out.Phase = "Readiness"
	out.Next = journeywire.Verify
	// Even a historical complete journal needs a fresh Verify before the GUI
	// can claim actual-account/current-process/local+central completion.
	return out
}
func running(o serviceproof.Observation) bool {
	return o.Presence == "present" && o.ConfigurationMatches && o.BinaryMatches && o.State == 4 && o.PID != 0
}
func (x *Executor) service(ctx context.Context, s *bootstrap.Store, v bootstrap.Inspection, k bootstrap.EffectKind) error {
	p := v.JourneyPlans.Updater
	var agent *bootstrap.AgentPlan
	if k == bootstrap.RegisterAgent || k == bootstrap.StartAgent {
		if v.JourneyPlans.AgentService == nil {
			return ErrJourney
		}
		p = *v.JourneyPlans.AgentService
		agent = v.JourneyPlans.Agent
	}
	hash, e := p.Digest()
	if e != nil {
		return ErrJourney
	}
	effect, e := s.BeginEffect(ctx, k, hash)
	if e != nil {
		return ErrJourney
	}
	start := k == bootstrap.StartUpdater || k == bootstrap.StartAgent
	if start {
		return s.StartService(ctx, effect.ID, p, agent)
	}
	if e = s.RegisterService(ctx, effect.ID, p, agent); e != nil {
		return ErrJourney
	}
	o, e := s.ObserveService(ctx, effect.ID, p, agent, false)
	if e != nil || o.Presence != "present" || !o.ConfigurationMatches || !o.BinaryMatches || o.State != 1 || o.PID != 0 {
		return ErrJourney
	}
	hash, e = o.DigestFor(effect.ID, p)
	if e != nil {
		return ErrJourney
	}
	return s.ResolveEffect(ctx, effect.ID, "confirmed", hash)
}
func (x *Executor) agentPlan(v bootstrap.Inspection, db *journeywire.Database) (bootstrap.AgentPlan, error) {
	if db == nil || v.Destination == nil {
		return bootstrap.AgentPlan{}, ErrJourney
	}
	d := v.Destination
	port, e := strconv.ParseUint(db.Port, 10, 16)
	if e != nil || strconv.FormatUint(port, 10) != db.Port {
		return bootstrap.AgentPlan{}, ErrJourney
	}
	id := v.DeviceID
	p := bootstrap.AgentPlan{Protocol: "agent-adoption/v1", InstallationID: v.InstallationID, AgentRoot: x.config.Agent.StateRoot, Profile: managed.Profile{ExpectedDeviceID: &id, ExpectedTenantID: v.TenantID, ExpectedStoreID: v.StoreID, Origin: x.config.Origin, IntervalSeconds: int(d.HotInterval), Source: source.Config{Host: db.Server, Port: uint16(port), Database: db.Database, User: db.User, SourceStore: d.SourceStore, Timezone: d.Timezone}}}
	if !p.Valid() {
		return bootstrap.AgentPlan{}, ErrJourney
	}
	return p, nil
}
func (x *Executor) packageFiles() error {
	for _, p := range []serviceproof.Plan{x.config.Updater, x.config.Agent} {
		f, e := os.Open(p.Executable)
		if e != nil {
			return ErrJourney
		}
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(f, 64*1024*1024+1))
		ce := f.Close()
		if e != nil || ce != nil || n == 0 || n > 64*1024*1024 || hex.EncodeToString(h.Sum(nil)) != p.ExecutableSHA256 {
			return ErrJourney
		}
	}
	return nil
}
func (x *Executor) reconcile(ctx context.Context, s *bootstrap.Store, v bootstrap.Inspection) error {
	for _, effect := range v.NativeEffects {
		if effect.Outcome != "pending" {
			continue
		}
		if !effect.Attempted {
			return ErrJourney
		}
		var hash string
		var err error
		if effect.Kind == bootstrap.ProtectDatabase {
			if v.JourneyPlans.Agent == nil {
				return ErrJourney
			}
			o, e := s.ObserveAgent(ctx, effect.ID, *v.JourneyPlans.Agent)
			if e != nil {
				return ErrJourney
			}
			hash, err = o.Digest()
		} else if effect.Kind == bootstrap.StartAgent {
			return ErrJourney // Verify, not generic SCM readiness.
		} else {
			p := v.JourneyPlans.Updater
			var agent *bootstrap.AgentPlan
			if effect.Kind == bootstrap.RegisterAgent {
				if v.JourneyPlans.AgentService == nil {
					return ErrJourney
				}
				p = *v.JourneyPlans.AgentService
				agent = v.JourneyPlans.Agent
			}
			start := effect.Kind == bootstrap.StartUpdater
			o, e := s.ObserveService(ctx, effect.ID, p, agent, start)
			if e != nil || o.Presence != "present" || !o.ConfigurationMatches || !o.BinaryMatches || start && !running(o) || !start && (o.State != 1 || o.PID != 0) {
				return ErrJourney
			}
			if start && !v.FirstHeartbeatConfirmed {
				return ErrJourney
			}
			hash, err = o.DigestFor(effect.ID, p)
		}
		if err != nil {
			return ErrJourney
		}
		if err = s.ResolveEffect(ctx, effect.ID, "confirmed", hash); err != nil {
			return ErrJourney
		}
		if effect.Kind == bootstrap.ProtectDatabase {
			_, err = s.Advance(ctx, bootstrap.AwaitingDatabase, bootstrap.DatabaseVerified)
		}
		if effect.Kind == bootstrap.RegisterAgent {
			_, err = s.Advance(ctx, bootstrap.DatabaseVerified, bootstrap.AgentRegistered)
		}
		return err
	}
	return ErrJourney
}
