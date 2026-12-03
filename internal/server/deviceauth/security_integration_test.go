//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func syntheticCode() string {
	seed := uuid.New()
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var b [8]byte
	for i := range b {
		b[i] = alphabet[seed[i]&31]
	}
	return string(b[:])
}
func TestDeviceConcurrentNonceConsumption(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	c, err := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := base64.RawURLEncoding.DecodeString(c.Nonce)
	signature := ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, n))
	var wg sync.WaitGroup
	out := make(chan error, 8)
	for range 8 {
		wg.Go(func() { _, e := f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, signature); out <- e })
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
		t.Fatal("nonce has multiple/no winners")
	}
	var count int
	if err = f.admin.QueryRow(f.ctx, "SELECT count(*) FROM core.device_sessions WHERE device_id=$1", p.DeviceID()).Scan(&count); err != nil || count != 1 {
		t.Fatal("nonce race minted duplicate sessions", err)
	}
}
func TestDeviceSessionBudgetConsumesVerifiedProof(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	for range 5 {
		key := uuid.New()
		hash := sha256.Sum256(key[:])
		f.exec(t, "INSERT INTO core.device_sessions(id,device_id,token_hash,issued_at,expires_at)VALUES($1,$2,$3,clock_timestamp(),clock_timestamp()+interval '10 minutes')", key, p.DeviceID(), hash[:])
	}
	c, err := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	nonce, _ := base64.RawURLEncoding.DecodeString(c.Nonce)
	sig := ed25519.Sign(f.private, deviceproof.ChallengeMessage(p.DeviceID(), c.ID, nonce))
	if _, err = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, sig); !errors.Is(err, deviceauth.ErrRate) {
		t.Fatal("session budget not enforced", err)
	}
	if _, err = f.service.Exchange(f.ctx, f.ip, p.DeviceID(), c.ID, c.Nonce, sig); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("verified nonce reusable after denial", err)
	}
}
func TestDeviceSignedJWTPolicyAndRegistryBinding(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	parsed, _, err := jwt.NewParser().ParseUnverified(access.Token, jwt.MapClaims{})
	if err != nil {
		t.Fatal("cannot inspect synthetic token metadata")
	}
	base, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("synthetic claims type")
	}
	for _, mode := range []string{"wrong issuer", "wrong audience", "wrong purpose", "wrong kid", "long lifetime", "wrong store", "wrong tenant", "algorithm confusion"} {
		t.Run(mode, func(t *testing.T) {
			claims := jwt.MapClaims{}
			for k, v := range base {
				claims[k] = v
			}
			jti := uuid.New()
			claims["jti"] = jti.String()
			method := jwt.SigningMethod(jwt.SigningMethodEdDSA)
			switch mode {
			case "wrong issuer":
				claims["iss"] = "other"
			case "wrong audience":
				claims["aud"] = "human"
			case "long lifetime":
				claims["exp"] = time.Now().Add(time.Hour).Unix()
			case "wrong store":
				claims["sid"] = uuid.NewString()
			case "wrong tenant":
				claims["tid"] = uuid.NewString()
			case "algorithm confusion":
				method = jwt.SigningMethodHS256
			}
			token := jwt.NewWithClaims(method, claims)
			token.Header["kid"] = parsed.Header["kid"]
			token.Header["typ"] = parsed.Header["typ"]
			if mode == "wrong purpose" {
				token.Header["typ"] = "JWT"
			}
			if mode == "wrong kid" {
				token.Header["kid"] = uuid.NewString()
			}
			var signing any = f.signing
			if mode == "algorithm confusion" {
				signing = []byte(f.signing)
			}
			raw, err := token.SignedString(signing)
			if err != nil {
				t.Fatal("cannot sign synthetic negative fixture")
			}
			hash := sha256.Sum256([]byte(raw))
			// Even a matching hash/session row must not rescue wrong purpose/key/claims.
			f.exec(t, "INSERT INTO core.device_sessions(id,device_id,token_hash,issued_at,expires_at)VALUES($1,$2,$3,statement_timestamp(),statement_timestamp()+interval '15 minutes')", jti, p.DeviceID(), hash[:])
			if _, err = f.service.Authenticate(f.ctx, raw); !errors.Is(err, deviceauth.ErrDenied) {
				t.Fatal("invalid signed credential accepted", err)
			}
		})
	}
}
func TestDeviceFailedReplacementRollsBackAndKeyReuseDenied(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	f.code = syntheticCode()
	f.issue(t, f.code)
	if _, err := f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))); !errors.Is(err, deviceauth.ErrDenied) {
		t.Fatal("old device key adopted into new device", err)
	}
	var err error
	f.public, f.private, err = ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, "CREATE FUNCTION core.synthetic_device_reject() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic failure'; END $$")
	f.exec(t, "CREATE TRIGGER synthetic_device_reject BEFORE INSERT ON core.devices FOR EACH ROW EXECUTE FUNCTION core.synthetic_device_reject()")
	t.Cleanup(func() {
		f.exec(t, "DROP TRIGGER synthetic_device_reject ON core.devices; DROP FUNCTION core.synthetic_device_reject()")
	})
	if _, err = f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public))); !errors.Is(err, deviceauth.ErrUnavailable) {
		t.Fatal("injected write failure hidden", err)
	}
	if _, err = f.service.Authenticate(f.ctx, access.Token); err != nil {
		t.Fatal("failed replacement revoked original device", err)
	}
	hash := sha256.Sum256([]byte(f.code))
	var consumed bool
	if err = f.admin.QueryRow(f.ctx, "SELECT used_at IS NOT NULL FROM core.pairing_codes WHERE code_hash=$1", hash[:]).Scan(&consumed); err != nil || consumed {
		t.Fatal("failed replacement consumed original code", err)
	}
	c, err := f.service.Challenge(f.ctx, f.ip, p.DeviceID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.core.Exec(f.ctx, "UPDATE core.device_challenges SET nonce_hash=$1 WHERE id=$2", bytes.Repeat([]byte{9}, 32), c.ID); err == nil {
		t.Fatal("challenge identity is mutable")
	}
}
