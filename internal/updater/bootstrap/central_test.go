package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// These are future-contract TLS fixtures, not proof of deployed central support.
func centralFixture(t *testing.T, handler http.HandlerFunc) *Central {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	p := fixtureProfile()
	p.Origin = server.URL
	c, e := NewCentral(p, roots)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(c.Close)
	// Fixture-only memory session; no real key, credential or identity service.
	c.token = []byte("fixture-token")
	c.until = time.Now().Add(time.Minute)
	return c
}
func fixtureKey() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{17}, 32)) }
func TestCentralUsesOnlyUpdaterRouteAndExactReceipt(t *testing.T) {
	h := fixtureHeartbeat()
	var calls atomic.Int32
	c := centralFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != heartbeatRoute || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Error("unexpected request")
		}
		w.Header().Set(protocolHeader, "1")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fixtureReceipt(h))
	})
	receipt, e := c.Publish(context.Background(), fixtureKey(), h)
	if e != nil || !receipt.Matches(h) || calls.Load() != 1 {
		t.Fatalf("not exactly one accepted observation: %v", e)
	}
}
func TestGeneric404NeverProvesAbsenceOrFallsBackToAgent(t *testing.T) {
	h := fixtureHeartbeat()
	var calls atomic.Int32
	c := centralFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != heartbeatRoute+"/"+h.ObservationID.String() {
			t.Error("fallback/unexpected route")
		}
		http.NotFound(w, r)
	})
	_, e := c.Lookup(context.Background(), fixtureKey(), h)
	if !errors.Is(e, ErrUnsupported) || errors.Is(e, ErrNotReceived) || calls.Load() != 1 {
		t.Fatalf("generic 404 became absence proof: %v", e)
	}
}
func TestOnlyVersionedAuthenticatedNegativeReceiptClosesAttempt(t *testing.T) {
	h := fixtureHeartbeat()
	c := centralFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("reconciliation wrote")
		}
		w.Header().Set(protocolHeader, "1")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_ = json.NewEncoder(w).Encode(absentReceipt{Protocol: h.Protocol, Component: "updater", ObservationID: h.ObservationID, Identity: h.Identity, Absent: true})
	})
	if _, e := c.Lookup(context.Background(), fixtureKey(), h); !errors.Is(e, ErrNotReceived) {
		t.Fatal(e)
	}
}
func TestUpdaterTransportNeverFollowsRedirectOrLeaksBearer(t *testing.T) {
	var leaked atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1) }))
	defer elsewhere.Close()
	c := centralFixture(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, elsewhere.URL, 302) })
	if _, e := c.Publish(context.Background(), fixtureKey(), fixtureHeartbeat()); e == nil || leaked.Load() != 0 {
		t.Fatal("redirect followed/accepted")
	}
}
func TestUpdaterRejectsWrongReceiptAndOversizedBody(t *testing.T) {
	for _, body := range []string{`{}`, string(bytes.Repeat([]byte("x"), 4097))} {
		t.Run(body[:1], func(t *testing.T) {
			c := centralFixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(protocolHeader, "1")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
			})
			if _, e := c.Publish(context.Background(), fixtureKey(), fixtureHeartbeat()); e == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}
