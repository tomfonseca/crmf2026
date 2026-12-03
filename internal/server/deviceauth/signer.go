// Package deviceauth authenticates devices, not human sessions or batch admission.
// Production wiring requires a separate purpose-specific pinned signing projection.
package deviceauth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrDenied      = errors.New("device authentication unavailable")
	ErrRate        = errors.New("device authentication limited")
	ErrUnavailable = errors.New("device authentication storage or signing unavailable")
)

const issuer = "crmf-ingest"
const audience = "crmf-device"
const tokenType = "crmf-device+jwt"

type Signer struct {
	key     ed25519.PrivateKey
	kid     uuid.UUID
	rateKey [32]byte
}

// NewSigner never generates/loads/adopts a key. Its caller must provide independent
// device-signing material, not the human MFA key, release key or device private key.
func NewSigner(key ed25519.PrivateKey, kid uuid.UUID) (*Signer, error) {
	if len(key) != ed25519.PrivateKeySize || kid == uuid.Nil || !bytes.Equal(ed25519.NewKeyFromSeed(key[:32]), key) {
		return nil, ErrUnavailable
	}
	s := &Signer{key: bytes.Clone(key), kid: kid}
	m := hmac.New(sha256.New, key[:32])
	_, _ = m.Write([]byte("CRMF/device-rate-key/v1"))
	copy(s.rateKey[:], m.Sum(nil))
	return s, nil
}

type claims struct {
	Tenant string `json:"tid"`
	Store  string `json:"sid"`
	jwt.RegisteredClaims
}

func (s *Signer) sign(p Principal, id uuid.UUID, at time.Time) (string, error) {
	c := claims{p.tenant.String(), p.store.String(), jwt.RegisteredClaims{Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: p.device.String(), ID: id.String(), IssuedAt: jwt.NewNumericDate(at), ExpiresAt: jwt.NewNumericDate(at.Add(15 * time.Minute))}}
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c)
	t.Header["kid"] = s.kid.String()
	t.Header["typ"] = tokenType
	raw, err := t.SignedString(s.key)
	if err != nil {
		return "", ErrUnavailable
	}
	return raw, nil
}
func canonicalUUID(s string) (uuid.UUID, bool) {
	u, e := uuid.Parse(s)
	return u, e == nil && u != uuid.Nil && u.String() == s
}
func (s *Signer) verify(raw string) (Principal, uuid.UUID, error) {
	zero := Principal{}
	if len(raw) > 4096 || len(raw) < 32 {
		return zero, uuid.Nil, ErrDenied
	}
	var c claims
	token, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		if t.Header["typ"] != tokenType || t.Header["kid"] != s.kid.String() {
			return nil, ErrDenied
		}
		return s.key.Public(), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || token == nil || !token.Valid || c.IssuedAt == nil || c.ExpiresAt == nil || len(c.Audience) != 1 || !c.ExpiresAt.After(c.IssuedAt.Time) || c.ExpiresAt.Sub(c.IssuedAt.Time) > 15*time.Minute {
		return zero, uuid.Nil, ErrDenied
	}
	d, ok := canonicalUUID(c.Subject)
	if !ok {
		return zero, uuid.Nil, ErrDenied
	}
	t, ok := canonicalUUID(c.Tenant)
	if !ok {
		return zero, uuid.Nil, ErrDenied
	}
	st, ok := canonicalUUID(c.Store)
	if !ok {
		return zero, uuid.Nil, ErrDenied
	}
	id, ok := canonicalUUID(c.ID)
	if !ok {
		return zero, uuid.Nil, ErrDenied
	}
	return Principal{d, t, st}, id, nil
}

// Principal is a device identity only. It is NOT a human auth.Scope, tenant pool
// authorization or permission to ingest. Live store/subscription/grace policy is
// checked separately on every future batch operation; heartbeats remain possible.
type Principal struct{ device, tenant, store uuid.UUID }

func (p Principal) DeviceID() uuid.UUID { return p.device }
func (p Principal) TenantID() uuid.UUID { return p.tenant }
func (p Principal) StoreID() uuid.UUID  { return p.store }
