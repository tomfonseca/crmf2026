//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/paircheck"
)

// The real server/TLS/PG commit runs normally. Only delivery back to the client
// is lost, once per configured path. No simulated server responses or DB writes.
type lostPairReplies struct {
	base      http.RoundTripper
	mu        sync.Mutex
	lost      map[string]bool
	pairCalls int
}

func (l *lostPairReplies) RoundTrip(r *http.Request) (*http.Response, error) {
	l.mu.Lock()
	if r.URL.Path == "/v1/devices/pair" {
		l.pairCalls++
	}
	lost, selected := l.lost[r.URL.Path]
	drop := selected && !lost
	if drop {
		l.lost[r.URL.Path] = true
	}
	l.mu.Unlock()
	resp, e := l.base.RoundTrip(r)
	if e != nil {
		return nil, e
	}
	if drop {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return nil, errors.New("synthetic committed response delivery lost")
	}
	return resp, nil
}
func TestDevicePairStateRealTLSLostPairAndConfirmationResponses(t *testing.T) {
	f := setup(t)
	h, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	url, client := boundedDeviceTLS(t, h)
	loss := &lostPairReplies{base: client.Transport, lost: map[string]bool{"/v1/devices/pair": false, "/v1/devices/pair-state/confirm": false}}
	broken := *client
	broken.Transport = loss
	api, e := ingestcontract.NewClientWithResponses(url, ingestcontract.WithHTTPClient(&broken))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = api.PairDeviceWithResponse(f.ctx, ingestcontract.DevicePairInput{Code: &f.code, PublicKey: base64.RawURLEncoding.EncodeToString(f.public), Signature: textPtr(base64.RawURLEncoding.EncodeToString(ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))))}); e == nil {
		t.Fatal("loss fixture failed")
	}
	if _, e = paircheck.Confirm(f.ctx, api, f.private); !errors.Is(e, paircheck.ErrUnconfirmed) {
		t.Fatal("lost confirmation was retried or hidden")
	}
	// A SECOND explicit user operation, not an automatic retry by the helper.
	binding, e := paircheck.Confirm(f.ctx, api, f.private)
	if e != nil || binding.Tenant != f.tenant || binding.Store != f.store {
		t.Fatal("wrong binding restored")
	}
	loss.mu.Lock()
	pairsSent := loss.pairCalls
	loss.mu.Unlock()
	if pairsSent != 1 {
		t.Fatal("blind pairing retry")
	}
	var pairs, checks, sessions int
	if f.admin.QueryRow(f.ctx, "SELECT (SELECT count(*) FROM core.audit_log WHERE actor_device_id=$1 AND action='device.paired'),(SELECT count(*) FROM core.audit_log WHERE actor_device_id=$1 AND action='device.pair_state_confirmed'),(SELECT count(*) FROM core.device_sessions WHERE device_id=$1)", binding.Device).Scan(&pairs, &checks, &sessions) != nil || pairs != 1 || checks != 2 || sessions != 0 {
		t.Fatal("lost-response resolution mutated identity or issued session")
	}
}
func TestDevicePairStateHTTPStrictMachineOnlyAndNoBindingBeforeProof(t *testing.T) {
	f := setup(t)
	f.pair(t)
	h, e := httpapi.NewDeviceHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	url, client := boundedDeviceTLS(t, h)
	for _, path := range []string{"/v1/devices/pair-state/challenge", "/v1/devices/pair-state/confirm"} {
		for _, tc := range []struct {
			body, key, value, suffix string
			want                     int
		}{{body: "{}", key: "Origin", value: "https://foreign.example.invalid", want: 403}, {body: "{}", key: "Cookie", value: "synthetic=not_a_session", want: 403}, {body: "{}", suffix: "?tenant_id=x", want: 400}, {body: `{"public_key":"x","public_key":"x"}`, want: 400}, {body: `{"public_key":"x","store_id":"x"}`, want: 400}, {body: `{"public_key":null}`, want: 400}, {body: `{} {}`, want: 400}} {
			req, e := http.NewRequestWithContext(f.ctx, "POST", url+path+tc.suffix, strings.NewReader(tc.body))
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Content-Type", "application/json")
			if tc.key != "" {
				req.Header.Set(tc.key, tc.value)
			}
			r, e := client.Do(req)
			if e != nil {
				t.Fatal("real transport rejected fixture unexpectedly")
			}
			_, _ = io.Copy(io.Discard, r.Body)
			_ = r.Body.Close()
			if r.StatusCode != tc.want || r.Header.Get("Cache-Control") != "no-store" || len(r.Cookies()) != 0 {
				t.Fatal("machine transport bypass")
			}
		}
	}
	api, e := ingestcontract.NewClientWithResponses(url, ingestcontract.WithHTTPClient(client))
	if e != nil {
		t.Fatal(e)
	}
	c, e := api.ChallengePairStateWithResponse(f.ctx, ingestcontract.PairStateChallengeInput{PublicKey: base64.RawURLEncoding.EncodeToString(f.public)})
	if e != nil || c.JSON200 == nil {
		t.Fatal("challenge failed")
	}
	if strings.Contains(string(c.Body), "device_id") || strings.Contains(string(c.Body), "tenant_id") || strings.Contains(string(c.Body), "store_id") || strings.Contains(string(c.Body), "access_token") {
		t.Fatal("binding disclosed before possession proof")
	}
}
