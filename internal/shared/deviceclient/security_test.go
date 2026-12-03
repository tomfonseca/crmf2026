package deviceclient_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/google/uuid"
)

func httptestProxy(t *testing.T, calls *atomic.Int32) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(502) }))
	t.Cleanup(s.Close)
	return s.URL
}
func newLegacyTLS(t *testing.T) *httptest.Server {
	t.Helper()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.TLS = &tls.Config{MaxVersion: tls.VersionTLS12}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}
func TestDeviceClientRejectsUnsafeConfigAndRequestEditors(t *testing.T) {
	for _, origin := range []string{"", "http://localhost", "https://user:password@localhost", "https://localhost/", "https://localhost?", "https://localhost#", "https://localhost/x", "https://LOCALHOST", "https://localhost.", "https://localhost:000443", "https://localhost:0", "https://localhost:65536", "https://localhost:", "https://[fe80::1%25lo]", "https://localhost\\evil", "https://fármacia.invalid"} {
		if c, e := deviceclient.New(deviceclient.Config{Origin: origin}); e != deviceclient.ErrConfig || c != nil {
			t.Fatal("unsafe authority accepted")
		}
	}
	d := deviceclient.DefaultLimits()
	for _, l := range []deviceclient.Limits{{RequestTimeout: 1}, {RequestTimeout: d.RequestTimeout + 1}, {MaxResponseBytes: d.MaxResponseBytes + 1}, {MaxConcurrent: 5}} {
		if c, e := deviceclient.New(deviceclient.Config{Origin: "https://example.invalid", Limits: l}); e != deviceclient.ErrConfig || c != nil {
			t.Fatal("unsafe/partial limits accepted")
		}
	}
	if c, e := deviceclient.New(deviceclient.Config{Origin: "https://example.invalid", RootCAs: x509.NewCertPool()}); e != deviceclient.ErrConfig || c != nil {
		t.Fatal("empty custom trust accepted")
	}
	var calls atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, challengeJSON)
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	called := false
	_, e = c.ChallengeDeviceWithResponse(context.Background(), ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()}, func(context.Context, *http.Request) error { called = true; return nil })
	if e != deviceclient.ErrUnavailable || called || calls.Load() != 0 {
		t.Fatal("mutable request option executed")
	}
	c.Close()
	c.Close()
	if challenge(t, c) != deviceclient.ErrUnavailable || calls.Load() != 0 {
		t.Fatal("closed client sent request")
	}
}
func TestDeviceClientRejectsRedirectCookiesCompressionAndMalformedResponses(t *testing.T) {
	var destination atomic.Int32
	target, _ := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) { destination.Add(1); w.WriteHeader(500) })
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		headers map[string]string
	}{
		{"redirect", 307, "", map[string]string{"Location": target.URL + "/capture"}},
		{"cookie", 200, challengeJSON, map[string]string{"Set-Cookie": "invalid_cookie_also_forbidden"}},
		{"compressed", 200, challengeJSON, map[string]string{"Content-Encoding": "gzip"}},
		{"trailers", 200, challengeJSON, map[string]string{"Trailer": "Set-Cookie"}},
		{"missing_cache", 200, challengeJSON, map[string]string{"Cache-Control": ""}},
		{"duplicate", 200, strings.Replace(challengeJSON, `"nonce":`, `"nonce":"x","nonce":`, 1), nil},
		{"unknown", 200, strings.TrimSuffix(challengeJSON, "}") + `,"tenant_id":"x"}`, nil},
		{"trailing", 200, challengeJSON + "{}", nil},
		{"null", 200, strings.Replace(challengeJSON, `"nonce":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`, `"nonce":null`, 1), nil},
		{"nested", 200, strings.Replace(challengeJSON, `"nonce":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"`, `"nonce":{}`, 1), nil},
		{"wrong_status", 201, challengeJSON, nil},
		{"wrong_problem", 429, `{"type":"urn:synthetic","title":"fixture","status":401}`, map[string]string{"Content-Type": "application/problem+json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			r.AddCert(target.Certificate())
			c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: r})
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			if challenge(t, c) != deviceclient.ErrUnavailable {
				t.Fatal("unsafe response accepted")
			}
		})
	}
	if destination.Load() != 0 {
		t.Fatal("redirect followed")
	}
}
func TestDeviceClientVerifiesHostnameProtocolAndIsolatesProxyEnvironment(t *testing.T) {
	var proxyCalls, requests atomic.Int32
	proxy := httptestProxy(t, &proxyCalls)
	t.Setenv("HTTPS_PROXY", proxy)
	t.Setenv("HTTP_PROXY", proxy)
	t.Setenv("ALL_PROXY", proxy)
	t.Setenv("NO_PROXY", "")
	s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, challengeJSON)
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if challenge(t, c) != nil || proxyCalls.Load() != 0 {
		t.Fatal("explicit direct TLS failed")
	}
	bad, e := deviceclient.New(deviceclient.Config{Origin: strings.Replace(s.URL, "127.0.0.1", "localhost", 1), RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer bad.Close()
	if challenge(t, bad) == nil || requests.Load() != 1 {
		t.Fatal("hostname verification bypassed")
	}
	legacy := newLegacyTLS(t)
	r := x509.NewCertPool()
	r.AddCert(legacy.Certificate())
	old, e := deviceclient.New(deviceclient.Config{Origin: legacy.URL, RootCAs: r})
	if e != nil {
		t.Fatal(e)
	}
	defer old.Close()
	if challenge(t, old) == nil {
		t.Fatal("TLS downgraded")
	}
}
func TestDeviceClientDoesNotReplayCommittedRequestAfterLostResponse(t *testing.T) {
	var calls atomic.Int32
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		calls.Add(1)
		conn, _, e := w.(http.Hijacker).Hijack()
		if e != nil {
			t.Error("fixture hijack failed")
			return
		}
		_ = conn.Close()
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for range 2 {
		if e = challenge(t, c); !errors.Is(e, deviceclient.ErrUnavailable) || strings.Contains(e.Error(), s.URL) {
			t.Fatal("unsanitized/hidden lost result")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("uncertain POST replayed")
	}
}
func TestDeviceClientPreservesBoundedProblemResponse(t *testing.T) {
	s, roots := tlsFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
		_, _ = fmt.Fprint(w, `{"type":"urn:synthetic","title":"fixture","status":429}`)
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	r, e := c.ChallengeDeviceWithResponse(context.Background(), ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()})
	if e != nil || r.StatusCode() != 429 || r.HTTPResponse.Header.Get("Retry-After") != "60" {
		t.Fatal("bounded protocol problem lost")
	}
}
