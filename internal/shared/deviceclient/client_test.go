package deviceclient_test

import (
	"context"
	"crypto/x509"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/google/uuid"
)

const challengeJSON = `{"challenge_id":"11111111-1111-4111-8111-111111111111","nonce":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","expires_at":"2030-01-01T00:00:00Z"}`

func tlsFixture(t *testing.T, h http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	s := httptest.NewUnstartedServer(h)
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.EnableHTTP2 = true
	s.StartTLS()
	t.Cleanup(s.Close)
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return s, roots
}
func challenge(t *testing.T, c *deviceclient.Client) error {
	t.Helper()
	_, e := c.ChallengeDeviceWithResponse(context.Background(), ingestcontract.DeviceChallengeInput{DeviceId: uuid.MustParse("11111111-1111-4111-8111-111111111111")})
	return e
}
func TestDeviceClientExplicitTrustedTLSAndNoBrowserTransport(t *testing.T) {
	s, roots := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.TLS.Version != 0x0304 || r.ProtoMajor != 1 || r.Method != "POST" || r.URL.Path != "/v1/devices/challenge" {
			t.Error("wrong TLS/protocol/scope")
		}
		for _, k := range []string{"Cookie", "Origin", "Referer", "Authorization", "Accept-Encoding", "Idempotency-Key"} {
			if len(r.Header.Values(k)) != 0 {
				t.Error("unsafe request header")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, challengeJSON)
	})
	c, e := deviceclient.New(deviceclient.Config{Origin: s.URL, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	resp, e := c.ChallengeDeviceWithResponse(context.Background(), ingestcontract.DeviceChallengeInput{DeviceId: uuid.New()})
	if e != nil || resp.JSON200 == nil {
		t.Fatal("explicit trusted TLS failed")
	}
	untrusted, e := deviceclient.New(deviceclient.Config{Origin: s.URL})
	if e != nil {
		t.Fatal(e)
	}
	defer untrusted.Close()
	if challenge(t, untrusted) == nil {
		t.Fatal("untrusted certificate accepted")
	}
}
