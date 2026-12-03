//go:build windows

package managed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	profile, e := ReadProfile(strings.NewReader(profileJSON))
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join(t.TempDir(), "installation")
	s, e := Create(context.Background(), root, profile, []byte("synthetic-private-password"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, root
}
func TestNativeProtectedInstallation(t *testing.T) {
	ctx := context.Background()
	s, root := newStore(t)
	key, pw, e := s.secrets()
	if e != nil || string(pw) != "synthetic-private-password" {
		t.Fatal("original secret not recovered")
	}
	defer clear(key)
	clear(pw)
	ciphertext, e := os.ReadFile(filepath.Join(root, "secrets.bin"))
	if e != nil || bytes.Contains(ciphertext, []byte("synthetic-private-password")) || bytes.Contains(ciphertext, key) {
		t.Fatal("plaintext on disk")
	}
	if other, e := Open(ctx, root); e == nil {
		_ = other.Close()
		t.Fatal("concurrent lease")
	}
	if _, e = Create(ctx, root, s.Config().Profile, []byte("replacement")); e == nil {
		t.Fatal("adopted existing identity")
	}
	if _, e = s.Pair(ctx, invalidCodeFixture, nil); e == nil {
		t.Fatal("invalid code accepted")
	}
	before, e := s.Status(ctx)
	if e != nil || before.Phase != "initialized" {
		t.Fatal("invalid code consumed intent")
	}
	originalID := s.Config().InstallationID
	if s.Close() != nil {
		t.Fatal("close")
	}
	reopened, e := Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	next, pw, e := reopened.secrets()
	clear(pw)
	defer clear(next)
	if e != nil || !bytes.Equal(key, next) || reopened.Config().InstallationID != originalID {
		t.Fatal("identity replaced")
	}
	if _, e = reopened.Capture(ctx, "2026-04-01", nil); e == nil {
		t.Fatal("capture before pairing")
	}
	if e = reopened.QueueOnce(ctx, nil); e == nil {
		t.Fatal("service before pairing")
	}
}
func TestNativeMissingOrCorruptCustodyFailsClosed(t *testing.T) {
	for _, kind := range []string{"missing", "corrupt", "config-edited", "spool-missing"} {
		t.Run(kind, func(t *testing.T) {
			s, root := newStore(t)
			profile := s.Config().Profile
			_ = s.Close()
			switch kind {
			case "missing":
				if os.Rename(filepath.Join(root, "secrets.bin"), filepath.Join(root, "original-ciphertext.preserved")) != nil {
					t.Fatal("rename")
				}
			case "corrupt":
				path := filepath.Join(root, "secrets.bin")
				b, _ := os.ReadFile(path)
				b[len(b)/2] ^= 1
				if os.WriteFile(path, b, 0600) != nil {
					t.Fatal("write")
				}
			case "config-edited":
				path := filepath.Join(root, "config.json")
				b, _ := os.ReadFile(path)
				b = bytes.Replace(b, []byte("example.invalid"), []byte("another.invalid"), 1)
				if os.WriteFile(path, b, 0600) != nil {
					t.Fatal("write")
				}
			case "spool-missing":
				if os.Rename(filepath.Join(root, "spool"), filepath.Join(root, "preserved-spool")) != nil {
					t.Fatal("rename")
				}
			}
			if opened, e := Open(context.Background(), root); e == nil {
				_ = opened.Close()
				t.Fatal("accepted missing/corrupt original state")
			}
			if _, e := Create(context.Background(), root, profile, []byte("replacement")); e == nil {
				t.Fatal("reinitialized original")
			}
		})
	}
}

// HTTPS fixture verifies possession with the real original DPAPI-backed key.
// It conserves opaque bytes only; it is NOT a fake analytical acceptance.
func TestNativeEnrollmentAndDurableSender(t *testing.T) {
	for _, lost := range []string{"none", "pair", "reserve", "upload", "wrong-store"} {
		t.Run(lost, func(t *testing.T) {
			ctx := context.Background()
			var mu sync.Mutex
			var public ed25519.PublicKey
			var root string
			identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}
			challenge := uuid.New()
			nonce := bytes.Repeat([]byte{7}, 32)
			encodedNonce := base64.RawURLEncoding.EncodeToString(nonce)
			var receipt rawprotocol.Status
			var stored []byte
			pairs, posts, puts := 0, 0, 0
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				lose := func() {
					c, _, err := w.(http.Hijacker).Hijack()
					if err == nil {
						_ = c.Close()
					}
				}
				write := func(status int, v any) { w.WriteHeader(status); _ = json.NewEncoder(w).Encode(v) }
				switch {
				case r.URL.Path == "/v1/devices/pair":
					pairs++
					var b map[string]string
					_ = json.NewDecoder(r.Body).Decode(&b)
					pub, _ := base64.RawURLEncoding.DecodeString(b["public_key"])
					sig, _ := base64.RawURLEncoding.DecodeString(b["signature"])
					if len(pub) != 32 || !ed25519.Verify(pub, deviceproof.PairMessage(b["code"], pub), sig) {
						t.Error("invalid possession")
						w.WriteHeader(400)
						return
					}
					public = pub
					// Original encrypted key must already exist when the FIRST POST arrives.
					cipher, err := readPrivate(filepath.Join(root, "secrets.bin"), 16384)
					if err != nil || len(cipher) == 0 {
						t.Error("network before durable custody")
					}
					if lost == "pair" {
						lose()
						return
					}
					write(201, identity)
				case r.URL.Path == "/v1/devices/pair-state/challenge":
					write(200, map[string]any{"challenge_id": challenge, "nonce": encodedNonce, "expires_at": time.Now().Add(time.Minute)})
				case r.URL.Path == "/v1/devices/pair-state/confirm":
					var b map[string]string
					_ = json.NewDecoder(r.Body).Decode(&b)
					sig, _ := base64.RawURLEncoding.DecodeString(b["signature"])
					if !ed25519.Verify(public, deviceproof.PairStateMessage(public, challenge, nonce), sig) {
						t.Error("wrong recovery key")
					}
					write(200, identity)
				case r.URL.Path == "/v1/devices/challenge":
					write(200, map[string]any{"challenge_id": challenge, "nonce": encodedNonce, "expires_at": time.Now().Add(time.Minute)})
				case r.URL.Path == "/v1/devices/token":
					var b map[string]string
					_ = json.NewDecoder(r.Body).Decode(&b)
					sig, _ := base64.RawURLEncoding.DecodeString(b["signature"])
					if !ed25519.Verify(public, deviceproof.ChallengeMessage(identity.DeviceID, challenge, nonce), sig) {
						t.Error("wrong session key")
					}
					write(200, map[string]any{"access_token": "synthetic-memory-only-token", "token_type": "Bearer", "expires_at": time.Now().Add(time.Minute)})
				case r.URL.Path == "/v1/batches" && r.Method == "POST":
					posts++
					announcement, err := batchmeta.Decode(r.Body)
					if err != nil {
						t.Error(err)
						w.WriteHeader(400)
						return
					}
					request, _ := uuid.Parse(r.Header.Get("Idempotency-Key"))
					receipt = rawprotocol.Status{Identity: identity, RequestID: request, BatchID: uuid.New(), State: "reserved", Announcement: announcement, RawOnly: true}
					if lost == "reserve" {
						lose()
						return
					}
					write(201, receipt)
				case r.Method == "PUT":
					puts++
					stored, _ = io.ReadAll(r.Body)
					sum := sha256.Sum256(stored)
					if hex.EncodeToString(sum[:]) != receipt.Announcement.SHA256 {
						t.Error("different payload")
					}
					receipt.State = "raw_received"
					receipt.RawVerified = true
					if lost == "upload" {
						lose()
						return
					}
					write(200, receipt)
				case r.Method == "GET":
					write(200, receipt)
				default:
					w.WriteHeader(404)
				}
			}))
			server.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
			server.StartTLS()
			defer server.Close()
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			profile, _ := ReadProfile(strings.NewReader(profileJSON))
			profile.Origin = server.URL
			profile.ExpectedTenantID = identity.TenantID
			profile.ExpectedStoreID = identity.StoreID
			if lost == "wrong-store" {
				profile.ExpectedStoreID = uuid.New()
			}
			root = filepath.Join(t.TempDir(), "installation")
			s, e := Create(ctx, root, profile, []byte("synthetic-private-password"))
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() {
				if s != nil {
					_ = s.Close()
				}
			})
			state, e := s.Pair(ctx, "ABCDEFGH", roots)
			if lost == "wrong-store" {
				if e == nil {
					t.Fatal("foreign binding accepted")
				}
				st, err := s.Status(ctx)
				if err != nil || st.Phase != "pair_attempted" {
					t.Fatal("original intent lost")
				}
				if _, err = s.RecoverPair(ctx, roots); err == nil {
					t.Fatal("foreign binding adopted on recovery")
				}
				return
			}
			if lost == "pair" {
				if e == nil {
					t.Fatal("lost pair success")
				}
				if _, e = s.Pair(ctx, "ABCDEFGH", roots); e == nil {
					t.Fatal("automatic pair replay")
				}
				_ = s.Close()
				s, e = Open(ctx, root)
				if e != nil {
					t.Fatal(e)
				}
				state, e = s.RecoverPair(ctx, roots)
			}
			if e != nil || state.Phase != "paired" || state.Identity != identity {
				t.Fatal("binding not confirmed", e)
			}
			if _, e = s.Pair(ctx, "ABCDEFGH", roots); e == nil {
				t.Fatal("paired again")
			}
			local, e := spool.Open(ctx, filepath.Join(root, "spool"), 4)
			if e != nil {
				t.Fatal(e)
			}
			lot, e := local.Begin(ctx, "2026-04-01")
			if e != nil {
				t.Fatal(e)
			}
			sealed, e := lot.Seal(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if local.Close() != nil {
				t.Fatal("close spool")
			}
			if _, e = s.Transfer(ctx, sealed.ID, "prepare", "hot", "synthetic-local-v1", roots); e != nil {
				t.Fatal(e)
			}
			_, e = s.Transfer(ctx, sealed.ID, "send", "", "", roots)
			if lost == "reserve" || lost == "upload" {
				if e == nil {
					t.Fatal("lost response succeeded")
				}
				if s.QueueOnce(ctx, roots) == nil {
					t.Fatal("automatic uncertain replay")
				}
				_ = s.Close()
				s, e = Open(ctx, root)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = s.Transfer(ctx, sealed.ID, "reconcile", "", "", roots); e != nil {
					t.Fatal(e)
				}
				if lost == "reserve" {
					_, e = s.Transfer(ctx, sealed.ID, "upload-reserved", "", "", roots)
				}
			}
			if e != nil {
				t.Fatal(e)
			}
			if s.Close() != nil {
				t.Fatal("close")
			}
			for _, name := range []string{"config.json", "secrets.bin", "state.db"} {
				b, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || bytes.Contains(b, []byte("synthetic-memory-only-token")) || bytes.Contains(b, []byte("synthetic-private-password")) {
					t.Fatal("secret/token persisted in plaintext")
				}
			}
			s, e = Open(ctx, root)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if s.QueueOnce(ctx, roots) != nil {
				t.Fatal("completed queue refused")
			}
			local, e = spool.Open(ctx, filepath.Join(root, "spool"), 4)
			if e != nil {
				t.Fatal(e)
			}
			_, data, e := local.ReadReady(ctx, sealed.ID)
			if e != nil || !bytes.Equal(data, stored) {
				t.Fatal("local source removed/changed")
			}
			_ = local.Close()
			mu.Lock()
			defer mu.Unlock()
			if pairs != 1 || posts != 1 || puts != 1 {
				t.Fatal("writes replayed", pairs, posts, puts)
			}
		})
	}
}
