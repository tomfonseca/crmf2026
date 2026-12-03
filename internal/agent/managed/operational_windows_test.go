//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestProtectedOperationalOriginalKeyAndLostHeartbeatNoReplay(t *testing.T) {
	for _, mode := range []string{"positive", "lost-heartbeat", "foreign", "denied"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			var public ed25519.PublicKey
			var config agentcontrol.Config
			nonce := bytes.Repeat([]byte{7}, 32)
			challenge := uuid.New()
			var posts, pairs atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v1/devices/challenge":
					_ = json.NewEncoder(w).Encode(map[string]any{"challenge_id": challenge, "nonce": base64.RawURLEncoding.EncodeToString(nonce), "expires_at": time.Now().Add(time.Minute)})
				case "/v1/devices/token":
					var in map[string]string
					_ = json.NewDecoder(r.Body).Decode(&in)
					sig, _ := base64.RawURLEncoding.DecodeString(in["signature"])
					if !ed25519.Verify(public, deviceproof.ChallengeMessage(config.DeviceID, challenge, nonce), sig) {
						t.Error("not original key")
						w.WriteHeader(400)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "synthetic-observation-token", "token_type": "Bearer", "expires_at": time.Now().Add(time.Minute)})
				case "/v1/devices/pair":
					pairs.Add(1)
					w.WriteHeader(400)
				case "/v1/devices/config", "/v1/devices/heartbeat":
					if r.Header.Get("Authorization") != "Bearer synthetic-observation-token" {
						t.Error("missing original session")
					}
					if r.URL.Path == "/v1/devices/heartbeat" {
						posts.Add(1)
						if mode == "lost-heartbeat" {
							conn, _, e := w.(http.Hijacker).Hijack()
							if e == nil {
								_ = conn.Close()
							}
							return
						}
					}
					if mode == "denied" {
						w.Header().Set("Content-Type", "application/problem+json")
						w.WriteHeader(401)
						_, _ = w.Write([]byte(`{"type":"denied","title":"denied","status":401}`))
						return
					}
					response := config
					if mode == "foreign" {
						response.StoreID = uuid.New()
						response.Version = response.Digest()
					}
					_ = json.NewEncoder(w).Encode(response)
				default:
					t.Error("unexpected request")
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			profile, e := ReadProfile(strings.NewReader(profileJSON))
			if e != nil {
				t.Fatal(e)
			}
			profile.Origin = server.URL
			root := filepath.Join(t.TempDir(), "managed")
			s, e := Create(ctx, root, profile, []byte("synthetic-original-password"))
			if e != nil {
				t.Fatal(e)
			}
			defer func() { _ = s.Close() }()
			key, pw, e := s.secrets()
			clear(pw)
			if e != nil {
				t.Fatal(e)
			}
			public = bytes.Clone(key.Public().(ed25519.PublicKey))
			clear(key)
			identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: profile.ExpectedTenantID, StoreID: profile.ExpectedStoreID}
			if s.phase(ctx, "initialized", "pair_attempted", rawprotocol.Identity{}) != nil || s.phase(ctx, "pair_attempted", "paired", identity) != nil {
				t.Fatal("synthetic local fixture binding")
			}
			now := time.Now().UTC()
			config = agentcontrol.Config{Schema: 1, Identity: identity, ServerTime: now, SessionExpires: now.Add(time.Minute), HeartbeatInterval: 60, Commands: []string{}}
			config.Version = config.Digest()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			original := map[string][]byte{}
			for _, name := range []string{"config.json", "secrets.bin"} {
				b, e := os.ReadFile(filepath.Join(root, name))
				if e != nil {
					t.Fatal(e)
				}
				original[name] = b
			}
			_, e = s.Configuration(ctx, roots)
			if mode == "foreign" || mode == "denied" {
				if e == nil {
					t.Fatal("unsafe config accepted")
				}
			} else if e != nil {
				t.Fatal(e)
			}
			_, e = s.Heartbeat(ctx, agentcontrol.Heartbeat{Schema: 1, AgentVersion: "dev", Arch: "amd64"}, roots)
			if mode == "positive" && e != nil || mode != "positive" && e == nil || posts.Load() != 1 || pairs.Load() != 0 {
				t.Fatal("heartbeat loss/identity fallback/replay", e)
			}
			for name, before := range original {
				after, e := os.ReadFile(filepath.Join(root, name))
				if e != nil || !bytes.Equal(before, after) {
					t.Fatal("original custody/config changed")
				}
			}
			for _, name := range []string{"config.json", "secrets.bin", "state.db"} {
				b, e := os.ReadFile(filepath.Join(root, name))
				if e != nil || bytes.Contains(b, []byte("synthetic-observation-token")) || bytes.Contains(b, []byte("synthetic-original-password")) {
					t.Fatal("plaintext credential persisted")
				}
			}
		})
	}
}
