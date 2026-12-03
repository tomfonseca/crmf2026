package bootstrap

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/shared/paircheck"
	"github.com/crmf/crmf/internal/shared/paircode"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

type pairAPI interface {
	paircheck.API
	PairDeviceWithResponse(context.Context, ingestcontract.DevicePairInput, ...ingestcontract.RequestEditorFn) (*ingestcontract.PairDeviceResponse, error)
}

func (s *Store) Pair(ctx context.Context, code string, roots *x509.CertPool) (Status, error) {
	api, e := deviceclient.New(deviceclient.Config{Origin: s.config.Profile.Origin, RootCAs: roots})
	if e != nil {
		return Status{}, ErrState
	}
	defer api.Close()
	return s.pair(ctx, code, api)
}
func (s *Store) pair(ctx context.Context, code string, api pairAPI) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Status{}, e
	}
	if r.Status.Phase == "paired" {
		return r.Status, nil
	}
	if r.Status.Phase == "pair_attempted" || pendingEffect(r) {
		return r.Status, ErrUncertain
	}
	if len(r.NativeEffects) > 0 && !confirmedEffect(r, InstallUpdater) {
		return r.Status, ErrState
	}
	if !paircode.Valid(code) {
		return r.Status, ErrState
	}
	key, e := s.key()
	if e != nil {
		return r.Status, e
	}
	defer clear(key)
	public := key.Public().(ed25519.PublicKey)
	signature := base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, deviceproof.PairMessage(code, public)))
	r.Status.Phase = "pair_attempted"
	r.Status.Revision++
	if e = s.save(ctx, r, "pair_attempted"); e != nil {
		return r.Status, e
	}
	response, e := api.PairDeviceWithResponse(ctx, ingestcontract.DevicePairInput{Code: &code, PublicKey: s.config.PublicKey, Signature: &signature})
	if e != nil || response == nil || response.StatusCode() != 201 || response.JSON201 == nil || response.HTTPResponse.Header.Get("Cache-Control") != "no-store" || len(response.HTTPResponse.Header.Values("Set-Cookie")) != 0 {
		return r.Status, ErrUncertain
	}
	b := response.JSON201
	binding := rawprotocol.Identity{DeviceID: b.DeviceId, TenantID: b.TenantId, StoreID: b.StoreId}
	return s.confirmPair(ctx, r, binding)
}
func (s *Store) confirmPair(ctx context.Context, r record, binding rawprotocol.Identity) (Status, error) {
	if binding != s.config.Profile.Identity {
		return r.Status, ErrUncertain
	}
	r.Status.Phase = "paired"
	r.Status.Revision++
	e := s.save(ctx, r, "paired")
	return r.Status, e
}

// RecoverPair never accepts a code or enrolls a second device. A negative or
// unavailable proof leaves the consumed attempt/key untouched.
func (s *Store) RecoverPair(ctx context.Context, roots *x509.CertPool) (Status, error) {
	api, e := deviceclient.New(deviceclient.Config{Origin: s.config.Profile.Origin, RootCAs: roots})
	if e != nil {
		return Status{}, ErrState
	}
	defer api.Close()
	return s.recoverPair(ctx, api)
}
func (s *Store) recoverPair(ctx context.Context, api paircheck.API) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Status{}, e
	}
	if r.Status.Phase == "paired" {
		return r.Status, nil
	}
	if r.Status.Phase != "pair_attempted" {
		return r.Status, ErrState
	}
	key, e := s.key()
	if e != nil {
		return r.Status, e
	}
	defer clear(key)
	b, e := paircheck.Confirm(ctx, api, key)
	if e != nil {
		return r.Status, ErrUncertain
	}
	return s.confirmPair(ctx, r, rawprotocol.Identity{DeviceID: b.Device, TenantID: b.Tenant, StoreID: b.Store})
}

// Reporter is an observation-only capability, not agent control/update/capture.
// Lookup must return ErrNotReceived ONLY for a contract-versioned, authenticated
// negative receipt. A generic 404 is ErrUnsupported, never absence proof.
type Reporter interface {
	Publish(context.Context, ed25519.PrivateKey, Heartbeat) (Receipt, error)
	Lookup(context.Context, ed25519.PrivateKey, Heartbeat) (Receipt, error)
}

// Report records intent before ONE POST. A previously attempted observation is
// only looked up, never replayed, including after timeout/process termination.
// A positive absence proof closes that attempt; the NEXT call creates a fresh
// observation ID and sequence. No loop silently writes on reconciliation.
func (s *Store) Report(ctx context.Context, version string, inventory machineinfo.Report, sender Reporter) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, e := s.load(ctx)
	if e != nil {
		return Status{}, e
	}
	if r.Status.Phase != "paired" || sender == nil || !buildVersion(version) || !inventory.Valid() {
		return r.Status, ErrState
	}
	key, e := s.key()
	if e != nil {
		return r.Status, e
	}
	defer clear(key)
	if r.Pending == nil {
		if r.Status.Sequence >= 1<<53-1 {
			return r.Status, ErrState
		}
		id, e := uuid.NewRandom()
		if e != nil {
			return r.Status, ErrState
		}
		r.Status.Sequence++
		r.Pending = &Heartbeat{Protocol: "updater-heartbeat/v1", Component: "updater", ObservationID: id, InstallationID: r.Status.InstallationID, Identity: r.Status.Identity, Sequence: r.Status.Sequence, Revision: r.Status.Revision, UpdaterVersion: version, Stage: r.Status.Stage, State: installationState(r.Status), Inventory: inventory}
		if !r.Pending.Valid() {
			return r.Status, ErrState
		}
		if e = s.save(ctx, r, ""); e != nil {
			return r.Status, e
		}
	}
	h := *r.Pending
	var receipt Receipt
	if r.Attempted {
		receipt, e = sender.Lookup(ctx, key, h)
		if e == ErrNotReceived {
			r.Pending = nil
			r.Attempted = false
			if e = s.save(ctx, r, ""); e != nil {
				return r.Status, e
			}
			return r.Status, ErrNotReceived
		}
	} else {
		r.Attempted = true
		if e = s.save(ctx, r, ""); e != nil {
			return r.Status, e
		}
		receipt, e = sender.Publish(ctx, key, h)
	}
	if e != nil {
		return r.Status, e
	}
	if !receipt.Matches(h) {
		return r.Status, ErrUncertain
	}
	event := ""
	if !r.Status.FirstHeartbeatConfirmed {
		first := receipt
		r.FirstReceipt = &first
		event = "first_heartbeat_confirmed"
	}
	r.LastReceipt = &receipt
	r.Status.FirstHeartbeatConfirmed = true
	r.Status.AcknowledgedStage = h.Stage
	r.Pending = nil
	r.Attempted = false
	e = s.save(ctx, r, event)
	return r.Status, e
}
