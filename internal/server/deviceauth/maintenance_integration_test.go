//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
)

func TestDeviceMaintenancePrunesOnlyExpiredState(t *testing.T) {
	f := setup(t)
	// Explicit synthetic cleanup inside the marker-checked disposable fixture only.
	f.exec(t, "TRUNCATE core.device_challenges,core.device_sessions")
	p := f.pair(t)
	access := f.access(t, p)
	challenge, e := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if e != nil {
		t.Fatal(e)
	}
	nonce := sha256.Sum256([]byte(uuid.NewString()))
	hash := sha256.Sum256(nonce[:])
	expiredChallenge := uuid.New()
	f.exec(t, "INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at)VALUES($1,$2,$3,statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute')", expiredChallenge, p.DeviceID(), hash[:])
	f.exec(t, "INSERT INTO core.device_sessions(id,device_id,token_hash,issued_at,expires_at)VALUES($1,$2,$3,statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute')", uuid.New(), p.DeviceID(), hash[:])
	f.exec(t, "INSERT INTO core.device_attempts(purpose,kind,slot,window_start,attempts) SELECT 'pair','ip',s,statement_timestamp()-interval '2 minutes',1 FROM generate_series(0,4095)s WHERE NOT EXISTS(SELECT 1 FROM core.device_attempts a WHERE a.purpose='pair' AND a.kind='ip' AND a.slot=s) LIMIT 1")
	f.exec(t, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant)
	f.exec(t, "UPDATE core.stores SET status='inactive' WHERE id=$1", f.store)
	m, e := deviceauth.NewMaintenance(f.ctx, f.core)
	if e != nil {
		t.Fatal(e)
	}
	got, e := m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{Challenges: 1, Sessions: 1, Attempts: 1}) {
		t.Fatal("expired-only cleanup failed", e)
	}
	if live, e := f.service.Authenticate(f.ctx, access.Token); e != nil || live != p {
		t.Fatal("live token invalidated by maintenance")
	}
	var retained bool
	if f.admin.QueryRow(f.ctx, "SELECT EXISTS(SELECT 1 FROM core.device_challenges WHERE id=$1 AND consumed_at IS NULL)", challenge.ID).Scan(&retained) != nil || !retained {
		t.Fatal("live challenge removed")
	}
	if _, e = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), expiredChallenge, base64.RawURLEncoding.EncodeToString(nonce[:]), ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), expiredChallenge, nonce[:]))); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("removed expired nonce replay accepted")
	}
	got, e = m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{}) {
		t.Fatal("empty pass changed live state")
	}
}
