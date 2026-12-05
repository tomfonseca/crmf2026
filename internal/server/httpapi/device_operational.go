package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/go-chi/chi/v5"
)

// NewDeviceOperationalHandler is a separate explicit machine capability, NOT
// mounted in New/NewDeviceHandler/cmd/server or any published runtime. Legacy
// requests remain observation-only; delta capture requires negotiated live
// policy and the operator gate. Connectors and commands remain disabled.
func NewDeviceOperationalHandler(service *deviceauth.Service, trusted []netip.Prefix) (*DeviceIngress, error) {
	if service == nil {
		return nil, ErrDeviceIngress
	}
	router := chi.NewRouter()
	fail := func(w http.ResponseWriter, e error) {
		switch {
		case errors.Is(e, deviceauth.ErrDenied):
			problem(w, 401, "device_proof_invalid", "Credencial de dispositivo inválida")
		case errors.Is(e, deviceauth.ErrRate):
			w.Header().Set("Retry-After", "60")
			problem(w, 429, "device_observation_limited", "Aguarde a próxima observação; não repita a escrita")
		case errors.Is(e, agentcontrol.ErrInvalid):
			problem(w, 400, "invalid_device_observation", "Revise o protocolo de observação")
		default:
			problem(w, 503, "device_observation_unconfirmed", "Observação não confirmada; preserve a identidade e não repita escritas incertas")
		}
	}
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, name := range []string{"Origin", "Referer", "Cookie", "Proxy-Authorization", "Content-Encoding", "Range", "Content-Range", "Idempotency-Key"} {
				if len(r.Header.Values(name)) != 0 {
					problem(w, 403, "machine_transport_required", "Use somente o protocolo de dispositivo")
					return
				}
			}
			if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || len(r.TransferEncoding) != 0 || len(r.Trailer) != 0 {
				fail(w, agentcontrol.ErrInvalid)
				return
			}
			auth := r.Header.Get("Authorization")
			if len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(auth, "Bearer ") || len(auth) <= 7 || len(auth) > 4103 || strings.IndexFunc(auth[7:], func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
				fail(w, deviceauth.ErrDenied)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	output := func(w http.ResponseWriter, r *http.Request, c agentcontrol.Config, e error) {
		if e != nil {
			fail(w, e)
			return
		}
		capabilities := agentcontrol.HeartbeatResponseCapabilities(r.Header.Values(agentcontrol.HeartbeatCapabilitiesHeader))
		if service.HistoryColdEnabled(r.Context(), c.TenantID) {
			capabilities += ",history-cold-v1"
		}
		w.Header().Set(agentcontrol.ConfigCapabilitiesHeader, capabilities)
		writeJSON(w, 200, c)
	}
	router.Get("/v1/devices/config", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 || len(r.Header.Values("Content-Type")) != 0 {
			fail(w, agentcontrol.ErrInvalid)
			return
		}
		c, e := service.ConfigurationWithCapabilities(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), agentcontrol.ParseConfigCapabilities(r.Header.Values(agentcontrol.ConfigCapabilitiesHeader)))
		output(w, r, c, e)
	})
	router.Post("/v1/devices/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength < 1 || r.ContentLength > 8192 || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/json" {
			fail(w, agentcontrol.ErrInvalid)
			return
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, 8193))
		if e != nil || len(b) > 8192 {
			fail(w, agentcontrol.ErrInvalid)
			return
		}
		h, e := agentcontrol.DecodeHeartbeat(b)
		if e != nil {
			fail(w, e)
			return
		}
		c, e := service.HeartbeatWithCapabilities(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), h, agentcontrol.ParseConfigCapabilities(r.Header.Values(agentcontrol.ConfigCapabilitiesHeader)))
		output(w, r, c, e)
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) { problem(w, 404, "not_found", "Recurso não encontrado") })
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		problem(w, 405, "method_not_allowed", "Método não permitido")
	})
	return newDeviceIngress(router, trusted, DefaultDeviceIngressLimits(), 8192)
}
