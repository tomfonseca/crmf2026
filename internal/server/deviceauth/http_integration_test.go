//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func textPtr(s string) *string { return &s }
func boundedDeviceTLS(t *testing.T, g *httpapi.DeviceIngress) (string, *http.Client) {
	t.Helper()
	seed := httptest.NewTLSServer(http.NotFoundHandler())
	cfg := seed.TLS.Clone()
	client := seed.Client()
	client.Timeout = 5 * time.Second
	seed.Close()
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	server, e := httpapi.NewDeviceServer(g)
	if e != nil {
		_ = listener.Close()
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- server.ServeTLS(listener, cfg) }()
	t.Cleanup(func() {
		_ = server.Close()
		select {
		case e := <-done:
			if e != nil {
				t.Error("bounded TLS server failed")
			}
		case <-time.After(2 * time.Second):
			t.Error("bounded TLS server did not stop")
		}
		client.CloseIdleConnections()
	})
	return "https://" + listener.Addr().String(), client
}
func TestDeviceMalformedHTTPIngressIsChargedBeforeDatabase(t *testing.T) {
	f := setup(t)
	g, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	url, client := boundedDeviceTLS(t, g)
	for i := range 121 {
		req, e := http.NewRequestWithContext(f.ctx, "POST", url+"/v1/devices/challenge", strings.NewReader("{"))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)}).String())
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal("real malformed ingress failed")
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		want := 400
		if i == 120 {
			want = 429
		}
		if resp.StatusCode != want || resp.Header.Get("Cache-Control") != "no-store" || len(resp.Cookies()) != 0 {
			t.Fatal("malformed ingress budget bypassed")
		}
	}
	var charged int
	if f.admin.QueryRow(f.ctx, "SELECT count(*) FROM core.device_attempts").Scan(&charged) != nil || charged != 0 {
		t.Fatal("malformed request reached durable proof service")
	}
}
func TestDeviceGeneratedClientOverRealTLSAndPostgreSQL(t *testing.T) {
	f := setup(t)
	handler, err := httpapi.NewDeviceHandler(f.service, nil)
	if err != nil {
		t.Fatal(err)
	}
	url, client := boundedDeviceTLS(t, handler)
	api, err := ingestcontract.NewClientWithResponses(url, ingestcontract.WithHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}
	paired, err := api.PairDeviceWithResponse(f.ctx, ingestcontract.DevicePairInput{Code: &f.code, PublicKey: base64.RawURLEncoding.EncodeToString(f.public), Signature: textPtr(base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))))})
	if err != nil || paired.JSON201 == nil {
		t.Fatal("real TLS pair failed", err)
	}
	if paired.JSON201.TenantId != f.tenant || paired.JSON201.StoreId != f.store || paired.HTTPResponse.Header.Get("Cache-Control") != "no-store" || len(paired.HTTPResponse.Cookies()) != 0 {
		t.Fatal("pair binding/transport invalid")
	}
	c, err := api.ChallengeDeviceWithResponse(f.ctx, ingestcontract.DeviceChallengeInput{DeviceId: paired.JSON201.DeviceId})
	if err != nil || c.JSON200 == nil {
		t.Fatal("real TLS challenge failed", err)
	}
	nonce, err := base64.RawURLEncoding.DecodeString(c.JSON200.Nonce)
	if err != nil {
		t.Fatal("nonce encoding invalid")
	}
	sig := ed25519.Sign(f.private, deviceproof.ChallengeMessage(paired.JSON201.DeviceId, c.JSON200.ChallengeId, nonce))
	a, err := api.ExchangeDeviceTokenWithResponse(f.ctx, ingestcontract.DeviceTokenInput{DeviceId: paired.JSON201.DeviceId, ChallengeId: c.JSON200.ChallengeId, Nonce: &c.JSON200.Nonce, Signature: textPtr(base64.RawURLEncoding.EncodeToString(sig))})
	if err != nil || a.JSON200 == nil {
		t.Fatal("real TLS token exchange failed", err)
	}
	if len(a.HTTPResponse.Cookies()) != 0 || a.HTTPResponse.Header.Get("Cache-Control") != "no-store" || string(a.JSON200.TokenType) != "Bearer" {
		t.Fatal("device exchange created browser transport")
	}
	p, err := f.service.Authenticate(f.ctx, a.JSON200.AccessToken)
	if err != nil || p.DeviceID() != paired.JSON201.DeviceId {
		t.Fatal("real TLS token not authenticated", err)
	}
	// This separate constructor must never silently add device endpoints to the
	// normal human/pilot router, which has no independent signing projection.
	w := httptest.NewRecorder()
	httpapi.New(nil, slog.New(slog.NewTextHandler(io.Discard, nil))).ServeHTTP(w, httptest.NewRequest("POST", "/v1/devices/pair", nil))
	if w.Code != 404 {
		t.Fatal("default router activated device pairing")
	}
}
func TestDeviceHTTPRejectsBrowserSelectorsAmbiguousJSONAndProxySpoofing(t *testing.T) {
	f := setup(t)
	h, err := httpapi.NewDeviceHandler(f.service, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(h)
	t.Cleanup(server.Close)
	client := server.Client()
	client.Timeout = 5 * time.Second
	for _, tc := range []struct {
		name, body, key, value, suffix string
		status                         int
	}{
		{name: "origin", body: `{"device_id":"00000000-0000-0000-0000-000000000000"}`, key: "Origin", value: "https://foreign.example.invalid", status: 403},
		{name: "cookie", body: `{}`, key: "Cookie", value: "session=synthetic_not_a_credential", status: 403},
		{name: "authorization", body: `{}`, key: "Authorization", value: "Bearer synthetic_not_a_credential", status: 403},
		{name: "query", body: `{}`, suffix: "?store=x", status: 400},
		{name: "force query", body: `{}`, suffix: "?", status: 400},
		{name: "duplicate", body: `{"device_id":"x","device_id":"x"}`, status: 400},
		{name: "selector", body: `{"device_id":"x","tenant_id":"x"}`, status: 400},
		{name: "null", body: `{"device_id":null}`, status: 400},
		{name: "case alias", body: `{"DEVICE_ID":"x"}`, status: 400},
		{name: "trailing", body: `{"device_id":"x"}{}`, status: 400},
		{name: "oversized", body: `{"device_id":"` + strings.Repeat("x", 4096) + `"}`, status: 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(f.ctx, "POST", server.URL+"/v1/devices/challenge"+tc.suffix, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if tc.key != "" {
				req.Header.Set(tc.key, tc.value)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body)
			if resp.StatusCode != tc.status || resp.Header.Get("Cache-Control") != "no-store" || len(resp.Cookies()) != 0 {
				t.Fatalf("transport guard status=%d, want %d", resp.StatusCode, tc.status)
			}
		})
	}
	f.exec(t, "TRUNCATE core.device_attempts")
	for i := range 21 {
		req, err := http.NewRequestWithContext(f.ctx, "POST", server.URL+"/v1/devices/challenge", strings.NewReader(`{"device_id":"`+uuid.NewString()+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)}).String())
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if i == 20 && resp.StatusCode != 429 {
			t.Fatal("untrusted forwarded header bypassed IP limit")
		}
	}
	if _, err = httpapi.NewDeviceHandler(f.service, []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}); err == nil {
		t.Fatal("trust-all proxy accepted")
	}
	if _, err = httpapi.NewDeviceHandler(nil, nil); err == nil {
		t.Fatal("absent signing dependency enabled handler")
	}
}
