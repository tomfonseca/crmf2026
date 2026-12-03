//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/migrate"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	ctx           context.Context
	admin, core   *pgxpool.Pool
	service       *deviceauth.Service
	tenant, store uuid.UUID
	code          string
	public        ed25519.PublicKey
	private       ed25519.PrivateKey
	ip            netip.Addr
	signing       ed25519.PrivateKey
}

func setup(t *testing.T) *fixture {
	t.Helper()
	host := os.Getenv("PGHOST")
	if os.Getenv("CRMF_DEVICE_TEST") != "1" || !strings.HasPrefix(host, "/tmp/crmf-device-") {
		t.Skip("requires nonce-owned network-disabled device PostgreSQL fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	dsn := "host=" + host + " port=55432 dbname=crmf_control user=crmf_migrator sslmode=disable"
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	var marker string
	if err = admin.QueryRow(ctx, "SELECT current_setting('cluster_name')").Scan(&marker); err != nil || marker != "crmf-device-fixture-v1" {
		t.Fatal("refusing migration outside owned device fixture")
	}
	if err = migrate.Up(ctx, dsn, "control"); err != nil {
		t.Fatal(err)
	}
	core, err := pgxpool.New(ctx, strings.Replace(dsn, "user=crmf_migrator", "user=crmf_core", 1)+" pool_max_conns=4")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(core.Close)
	// This database exists only for this synthetic suite, never a partner database.
	if _, err = admin.Exec(ctx, "TRUNCATE core.device_attempts"); err != nil {
		t.Fatal(err)
	}
	_, signing, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := deviceauth.NewSigner(signing, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	service, err := deviceauth.New(core, signer)
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{ctx, admin, core, service, uuid.New(), uuid.New(), "ABCDEFGH", public, private, netip.MustParseAddr("192.0.2.1"), signing}
	slug := "d_" + strings.ReplaceAll(f.tenant.String(), "-", "")
	plan := uuid.New()
	f.exec(t, "INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months,modules)VALUES($1,$2,'Synthetic',0,5400,3,15,6,ARRAY['core'])", plan, slug)
	f.exec(t, "INSERT INTO core.tenants(id,slug,legal_name,cnpj,status,schema_name,db_role,schema_version)VALUES($1,$2,'Synthetic',NULL,'trial',$3,$4,2)", f.tenant, slug, "t_"+slug, "r_"+slug)
	f.exec(t, "INSERT INTO core.subscriptions(id,tenant_id,plan_id,status)VALUES($1,$2,$3,'trialing')", uuid.New(), f.tenant, plan)
	f.exec(t, "INSERT INTO core.tenant_provisioning(tenant_id,secret_version,state)VALUES($1,'synthetic-version','ready')", f.tenant)
	f.exec(t, "INSERT INTO core.stores(id,tenant_id,code,name,cnpj,status)VALUES($1,$2,'synthetic','Synthetic','00000000000000','active')", f.store, f.tenant)
	// Code hashes are globally unique; choose a different canonical code per fixture.
	alphabet := "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	seed := uuid.New()
	var code [8]byte
	for i := range code {
		code[i] = alphabet[seed[i]&31]
	}
	f.code = string(code[:])
	f.issue(t, f.code)
	return f
}
func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.admin.Exec(f.ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) issue(t *testing.T, code string) {
	t.Helper()
	hash := sha256.Sum256([]byte(code))
	f.exec(t, "INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at) SELECT $1,id,version,clock_timestamp(),clock_timestamp()+interval '72 hours' FROM core.stores WHERE id=$2", hash[:], f.store)
}
func (f *fixture) pair(t *testing.T) deviceauth.Principal {
	t.Helper()
	p, err := f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public)))
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func (f *fixture) access(t *testing.T, p deviceauth.Principal) deviceauth.Access {
	t.Helper()
	c, err := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := base64.RawURLEncoding.DecodeString(c.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce)))
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func TestDeviceRealPairChallengeExchangeAndReplacement(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	if p.DeviceID() == uuid.Nil || p.TenantID() != f.tenant || p.StoreID() != f.store {
		t.Fatal("server binding lost")
	}
	if _, err := f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("code replay accepted", err)
	}
	a := f.access(t, p)
	if a.ExpiresAt.Before(time.Now().Add(14*time.Minute)) || a.ExpiresAt.After(time.Now().Add(15*time.Minute)) {
		t.Fatal("token lifetime invalid")
	}
	got, err := f.service.Authenticate(f.ctx, a.Token)
	if err != nil || got != p {
		t.Fatal("legitimate device session rejected", err)
	}
	if _, err = f.core.Exec(f.ctx, "SELECT id FROM auth.users LIMIT 0"); err == nil {
		t.Fatal("device runtime can read human identity")
	}
	f.code = syntheticCode()
	f.issue(t, f.code)
	f.public, f.private, err = ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	replacement := f.pair(t)
	if replacement.DeviceID() == p.DeviceID() {
		t.Fatal("device identity adopted")
	}
	if _, err = f.service.Authenticate(f.ctx, a.Token); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("revoked device token accepted", err)
	}
	if _, err = f.service.Challenge(f.ctx, f.ip, p.DeviceID()); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("revoked device challenge accepted", err)
	}
	var active, used, humans int
	if err = f.admin.QueryRow(f.ctx, "SELECT count(*) FROM core.devices WHERE store_id=$1 AND status='active'", f.store).Scan(&active); err != nil || active != 1 {
		t.Fatal("replacement not atomic", err)
	}
	if err = f.admin.QueryRow(f.ctx, "SELECT count(*) FROM core.pairing_codes WHERE store_id=$1 AND used_at IS NOT NULL", f.store).Scan(&used); err != nil || used != 2 {
		t.Fatal("proof consumption mismatch", err)
	}
	if err = f.admin.QueryRow(f.ctx, "SELECT count(*) FROM auth.user_sessions").Scan(&humans); err != nil || humans != 0 {
		t.Fatal("device auth fabricated a human session", err)
	}
	f.exec(t, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant)
	// Device identity can authenticate for heartbeat, not authorize batch admission.
	fresh := f.access(t, replacement)
	if _, err = f.service.Authenticate(f.ctx, fresh.Token); err != nil {
		t.Fatal("suspension incorrectly disables identity/heartbeat", err)
	}
}
func TestDeviceProofReplaySignatureBindingAndExpiry(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	c, err := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ := base64.RawURLEncoding.DecodeString(c.Nonce)
	if _, err = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, bytes.Repeat([]byte{1}, 64)); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("invalid signature accepted", err)
	}
	if _, err = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce))); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("failed signature nonce reusable", err)
	}
	c, err = f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ = base64.RawURLEncoding.DecodeString(c.Nonce)
	signature := ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce))
	a, err := f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, signature)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, signature); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("nonce replay accepted", err)
	}
	mutated := []byte(a.Token)
	mutated[len(mutated)-2] ^= 1
	if _, err = f.service.Authenticate(f.ctx, string(mutated)); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("tampered token accepted", err)
	}
	f.exec(t, "UPDATE core.device_sessions SET issued_at=statement_timestamp()-interval '16 minutes',expires_at=statement_timestamp()-interval '1 minute' WHERE device_id=$1", p.DeviceID())
	if _, err = f.service.Authenticate(f.ctx, a.Token); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("expired DB session accepted", err)
	}
	f.exec(t, "DELETE FROM core.device_attempts WHERE purpose='token'") // Isolate expiry from the preceding abuse-budget test traffic.
	expired := uuid.New()
	nonce = make([]byte, 32)
	if _, err = rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(nonce)
	f.exec(t, "INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at)VALUES($1,$2,$3,statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute')", expired, p.DeviceID(), digest[:])
	if _, err = f.service.Exchange(f.ctx, netip.MustParseAddr("192.0.2.2"), p.DeviceID(), expired, base64.RawURLEncoding.EncodeToString(nonce), ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), expired, nonce))); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("expired challenge accepted", err)
	}
}
func TestDeviceConcurrentPairingAndRateLimits(t *testing.T) {
	f := setup(t)
	var wg sync.WaitGroup
	out := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			_, err := f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public)))
			out <- err
		})
	}
	wg.Wait()
	close(out)
	successes := 0
	for err := range out {
		if err == nil {
			successes++
		} else if !errors.Is(err, deviceauth.ErrDenied) && !errors.Is(err, deviceauth.ErrRate) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatal("pairing race has multiple/no winners")
	}
	for range 5 {
		_, _ = f.service.Challenge(f.ctx, f.ip, uuid.Nil)
	}
	if _, err := f.service.Challenge(f.ctx, f.ip, uuid.Nil); !errors.Is(err, deviceauth.ErrRate) {
		t.Fatal("failed lookup attempts not persisted", err)
	}
}
func TestDeviceBindingGuardsAndPairingState(t *testing.T) {
	for _, mode := range []string{"wrong proof", "expired code", "stale version", "suspended tenant", "invalid policy"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			signature := ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))
			switch mode {
			case "wrong proof":
				signature = bytes.Repeat([]byte{1}, 64)
			case "expired code":
				f.code = syntheticCode()
				h := sha256.Sum256([]byte(f.code))
				f.exec(t, "INSERT INTO core.pairing_codes(code_hash,store_id,store_version,created_at,expires_at)VALUES($1,$2,1,clock_timestamp()-interval '74 hours',clock_timestamp()-interval '1 hour')", h[:], f.store)
				signature = ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))
			case "stale version":
				f.exec(t, "UPDATE core.stores SET name='Synthetic changed',version=version+1 WHERE id=$1", f.store)
			case "suspended tenant":
				f.exec(t, "UPDATE core.tenants SET status='suspended' WHERE id=$1", f.tenant)
			case "invalid policy":
				f.exec(t, "UPDATE core.subscriptions SET overrides='{\"unknown\":1}' WHERE tenant_id=$1", f.tenant)
			}
			if _, err := f.service.Pair(f.ctx, f.ip, f.code, f.public, signature); err == nil {
				t.Fatal("invalid admission accepted")
			}
		})
	}
	f := setup(t)
	p := f.pair(t)
	if _, err := f.core.Exec(f.ctx, "UPDATE core.devices SET public_key=$1 WHERE id=$2", bytes.Repeat([]byte{1}, 32), p.DeviceID()); err == nil {
		t.Fatal("device binding mutable")
	}
	f.exec(t, "UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp() WHERE id=$1", p.DeviceID())
	if _, err := f.core.Exec(f.ctx, "UPDATE core.devices SET status='active' WHERE id=$1", p.DeviceID()); err == nil {
		t.Fatal("revoked device resurrected")
	}
}
