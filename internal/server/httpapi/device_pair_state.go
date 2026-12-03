package httpapi

import (
	"crypto/ed25519"
	"net/http"
	"net/netip"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Mounted only beneath the same explicit machine ingress/transport middleware.
func mountDevicePairState(router chi.Router, service *deviceauth.Service, fail func(http.ResponseWriter, error), peer func(http.ResponseWriter, *http.Request) (netip.Addr, bool)) {
	router.Post("/v1/devices/pair-state/challenge", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Public string `json:"public_key"`
		}
		if !decodeRequiredJSON(w, r, &in, []string{"public_key"}, "invalid_device_request", "Revise a chave original") {
			return
		}
		ip, ok := peer(w, r)
		if !ok {
			return
		}
		c, e := service.PairStateChallenge(r.Context(), ip, ed25519.PublicKey(deviceBytes(in.Public, 32)))
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, 200, struct {
			ID      uuid.UUID `json:"challenge_id"`
			Nonce   string    `json:"nonce"`
			Expires time.Time `json:"expires_at"`
		}{c.ID, c.Nonce, c.ExpiresAt})
	})
	router.Post("/v1/devices/pair-state/confirm", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Public    string `json:"public_key"`
			Challenge string `json:"challenge_id"`
			Nonce     string `json:"nonce"`
			Signature string `json:"signature"`
		}
		if !decodeRequiredJSON(w, r, &in, []string{"public_key", "challenge_id", "nonce", "signature"}, "invalid_device_request", "Revise a prova da chave original") {
			return
		}
		ip, ok := peer(w, r)
		if !ok {
			return
		}
		p, e := service.ConfirmPairState(r.Context(), ip, ed25519.PublicKey(deviceBytes(in.Public, 32)), deviceID(in.Challenge), in.Nonce, deviceBytes(in.Signature, 64))
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, 200, struct {
			Device uuid.UUID `json:"device_id"`
			Tenant uuid.UUID `json:"tenant_id"`
			Store  uuid.UUID `json:"store_id"`
		}{p.DeviceID(), p.TenantID(), p.StoreID()})
	})
}
