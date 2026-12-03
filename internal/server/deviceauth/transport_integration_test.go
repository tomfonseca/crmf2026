//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/paircheck"
)

func strictDeviceClient(t *testing.T, url string, seed *http.Client) *deviceclient.Client {
	t.Helper()
	tr, ok := seed.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs == nil {
		t.Fatal("fixture public trust unavailable")
	}
	c, e := deviceclient.New(deviceclient.Config{Origin: url, RootCAs: tr.TLSClientConfig.RootCAs})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	return c
}
func TestDeviceRestrictedHTTPSClientRealTLSPostgreSQLAndCrypto(t *testing.T) {
	f := setup(t)
	handler, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	url, seed := boundedDeviceTLS(t, handler)
	api := strictDeviceClient(t, url, seed)
	paired, e := api.PairDeviceWithResponse(f.ctx, ingestcontract.DevicePairInput{Code: &f.code, PublicKey: base64.RawURLEncoding.EncodeToString(f.public), Signature: textPtr(base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))))})
	if e != nil || paired.JSON201 == nil {
		t.Fatal("restricted pair failed")
	}
	binding, e := paircheck.Confirm(f.ctx, api, f.private)
	if e != nil || binding.Device != paired.JSON201.DeviceId || binding.Tenant != f.tenant || binding.Store != f.store {
		t.Fatal("restricted state confirmation failed")
	}
	c, e := api.ChallengeDeviceWithResponse(f.ctx, ingestcontract.DeviceChallengeInput{DeviceId: binding.Device})
	if e != nil || c.JSON200 == nil {
		t.Fatal("restricted challenge failed")
	}
	nonce, e := base64.RawURLEncoding.DecodeString(c.JSON200.Nonce)
	if e != nil {
		t.Fatal(e)
	}
	access, e := api.ExchangeDeviceTokenWithResponse(f.ctx, ingestcontract.DeviceTokenInput{DeviceId: binding.Device, ChallengeId: c.JSON200.ChallengeId, Nonce: &c.JSON200.Nonce, Signature: textPtr(base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.private, deviceproof.ChallengeMessage(binding.Device, c.JSON200.ChallengeId, nonce))))})
	if e != nil || access.JSON200 == nil {
		t.Fatal("restricted token exchange failed")
	}
	if p, e := f.service.Authenticate(f.ctx, access.JSON200.AccessToken); e != nil || p.DeviceID() != binding.Device {
		t.Fatal("restricted token not authenticated")
	}
}

// Drop on the first SUCCESS WriteHeader, which happens after real service commit.
// Unwrap preserves ResponseController deadlines; no forged server responses.
type lostCommittedResponse struct {
	http.ResponseWriter
	once             *atomic.Bool
	started, dropped bool
}

func (w *lostCommittedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *lostCommittedResponse) WriteHeader(code int) {
	if w.started {
		return
	}
	w.started = true
	if code >= 200 && code < 300 && w.once.CompareAndSwap(false, true) {
		w.dropped = true
		conn, _, e := http.NewResponseController(w.ResponseWriter).Hijack()
		if e == nil {
			_ = conn.Close()
		}
		return
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *lostCommittedResponse) Write(b []byte) (int, error) {
	if !w.started {
		w.WriteHeader(200)
	}
	if w.dropped {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}
func TestDeviceRestrictedHTTPSLostCommittedPairAndConfirmationNeverReplay(t *testing.T) {
	f := setup(t)
	inner, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	var pairDrop, stateDrop atomic.Bool
	var pairCalls atomic.Int32
	// Extra fixture ingress supplies real deadlines outside the response-drop hook;
	// the original machine ingress remains intact beneath it, not bypassed.
	outer, e := httpapi.NewDeviceIngress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices/pair":
			pairCalls.Add(1)
			w = &lostCommittedResponse{ResponseWriter: w, once: &pairDrop}
		case "/v1/devices/pair-state/confirm":
			w = &lostCommittedResponse{ResponseWriter: w, once: &stateDrop}
		}
		inner.ServeHTTP(w, r)
	}), nil, httpapi.DefaultDeviceIngressLimits())
	if e != nil {
		t.Fatal(e)
	}
	url, seed := boundedDeviceTLS(t, outer)
	api := strictDeviceClient(t, url, seed)
	if _, e = api.PairDeviceWithResponse(f.ctx, ingestcontract.DevicePairInput{Code: &f.code, PublicKey: base64.RawURLEncoding.EncodeToString(f.public), Signature: textPtr(base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))))}); !errors.Is(e, deviceclient.ErrUnavailable) {
		t.Fatal("lost committed pair not uncertain")
	}
	if _, e = paircheck.Confirm(f.ctx, api, f.private); e != paircheck.ErrUnconfirmed {
		t.Fatal("lost committed check retried/hidden")
	}
	binding, e := paircheck.Confirm(f.ctx, api, f.private)
	if e != nil || binding.Tenant != f.tenant || binding.Store != f.store || pairCalls.Load() != 1 {
		t.Fatal("original binding not recovered without re-pair")
	}
	var pairs, confirmed, sessions int
	if f.admin.QueryRow(f.ctx, "SELECT (SELECT count(*) FROM core.audit_log WHERE actor_device_id=$1 AND action='device.paired'),(SELECT count(*) FROM core.audit_log WHERE actor_device_id=$1 AND action='device.pair_state_confirmed'),(SELECT count(*) FROM core.device_sessions WHERE device_id=$1)", binding.Device).Scan(&pairs, &confirmed, &sessions) != nil || pairs != 1 || confirmed != 2 || sessions != 0 {
		t.Fatal("committed loss mutated identity or minted session")
	}
}
