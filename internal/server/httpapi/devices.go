package httpapi

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// NewDeviceHandler is an explicitly constructed machine-only subrouter. It is
// NOT mounted by New/newRouter or cmd/server: production needs pinned independent
// signing custody and operator/profile review before this surface is enabled.
func NewDeviceHandler(service *deviceauth.Service, trusted []netip.Prefix) (*DeviceIngress, error) {
	if service == nil {
		return nil, deviceauth.ErrUnavailable
	}
	for _, p := range trusted {
		if !p.IsValid() || p.Bits() == 0 || p.Masked() != p {
			return nil, deviceauth.ErrUnavailable
		}
	}
	proxies := append([]netip.Prefix(nil), trusted...)
	router := chi.NewRouter()
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, deviceauth.ErrDenied):
			problem(w, 401, "device_proof_invalid", "Prova de dispositivo inválida ou indisponível")
		case errors.Is(err, deviceauth.ErrRate):
			w.Header().Set("Retry-After", "60")
			problem(w, 429, "device_rate_limited", "Aguarde antes de tentar novamente")
		default:
			problem(w, 503, "device_auth_unavailable", "Resultado não confirmado. Preserve a chave original e consulte o estado explicitamente; não repita o pareamento automaticamente")
		}
	}
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			for _, name := range []string{"Origin", "Referer", "Cookie", "Authorization"} {
				if len(r.Header.Values(name)) > 0 {
					problem(w, 403, "machine_transport_required", "Use o protocolo de dispositivo sem credenciais do navegador")
					return
				}
			}
			if r.URL.RawQuery != "" || r.URL.ForceQuery {
				problem(w, 400, "invalid_request", "Seletores adicionais não são aceitos")
				return
			}
			if r.Method != "POST" {
				w.Header().Set("Allow", "POST")
				problem(w, 405, "method_not_allowed", "Método não permitido")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			next.ServeHTTP(w, r)
		})
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) { problem(w, 404, "not_found", "Recurso não encontrado") })
	peer := func(w http.ResponseWriter, r *http.Request) (netip.Addr, bool) {
		ip, e := sourceIP(r, proxies)
		if e != nil {
			problem(w, 400, "invalid_peer", "Origem inválida")
			return netip.Addr{}, false
		}
		return ip, true
	}
	router.Post("/v1/devices/pair", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code      string `json:"code"`
			Public    string `json:"public_key"`
			Signature string `json:"signature"`
		}
		if !decodeRequiredJSON(w, r, &in, []string{"code", "public_key", "signature"}, "invalid_device_request", "Revise os dados de pareamento") {
			return
		}
		ip, ok := peer(w, r)
		if !ok {
			return
		}
		p, err := service.Pair(r.Context(), ip, in.Code, ed25519.PublicKey(deviceBytes(in.Public, 32)), deviceBytes(in.Signature, 64))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 201, struct {
			Device uuid.UUID `json:"device_id"`
			Tenant uuid.UUID `json:"tenant_id"`
			Store  uuid.UUID `json:"store_id"`
		}{p.DeviceID(), p.TenantID(), p.StoreID()})
	})
	router.Post("/v1/devices/challenge", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Device string `json:"device_id"`
		}
		if !decodeRequiredJSON(w, r, &in, []string{"device_id"}, "invalid_device_request", "Revise o dispositivo") {
			return
		}
		ip, ok := peer(w, r)
		if !ok {
			return
		}
		c, err := service.Challenge(r.Context(), ip, deviceID(in.Device))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, struct {
			ID      uuid.UUID `json:"challenge_id"`
			Nonce   string    `json:"nonce"`
			Expires time.Time `json:"expires_at"`
		}{c.ID, c.Nonce, c.ExpiresAt})
	})
	router.Post("/v1/devices/token", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Device    string `json:"device_id"`
			Challenge string `json:"challenge_id"`
			Nonce     string `json:"nonce"`
			Signature string `json:"signature"`
		}
		if !decodeRequiredJSON(w, r, &in, []string{"device_id", "challenge_id", "nonce", "signature"}, "invalid_device_request", "Revise a prova de dispositivo") {
			return
		}
		ip, ok := peer(w, r)
		if !ok {
			return
		}
		a, err := service.Exchange(r.Context(), ip, deviceID(in.Device), deviceID(in.Challenge), in.Nonce, deviceBytes(in.Signature, 64))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, struct {
			Token   string    `json:"access_token"`
			Type    string    `json:"token_type"`
			Expires time.Time `json:"expires_at"`
		}{a.Token, "Bearer", a.ExpiresAt})
	})
	mountDevicePairState(router, service, fail, peer)
	return NewDeviceIngress(router, proxies, DefaultDeviceIngressLimits())
}
func deviceID(raw string) uuid.UUID {
	u, e := uuid.Parse(raw)
	if e != nil || u == uuid.Nil || u.String() != raw {
		return uuid.Nil
	}
	return u
}
func deviceBytes(raw string, size int) []byte {
	if len(raw) != base64.RawURLEncoding.EncodedLen(size) {
		return nil
	}
	b, e := base64.RawURLEncoding.Strict().DecodeString(raw)
	if e != nil || len(b) != size || base64.RawURLEncoding.EncodeToString(b) != raw {
		return nil
	}
	return b
}
