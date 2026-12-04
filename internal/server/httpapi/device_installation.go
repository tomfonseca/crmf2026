package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func prevalidateFailure(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, deviceauth.ErrDenied):
		problem(w, 401, "installation_code_rejected", "Código inválido ou expirado; gere um novo código no QG")
	case errors.Is(e, deviceauth.ErrRate):
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "installation_attempts_limited", "Limite de tentativas; aguarde antes de tentar novamente")
	case errors.Is(e, deviceauth.ErrInstallStoreUnavailable):
		problem(w, 409, "installation_store_unavailable", "Loja indisponível para instalação; consulte o responsável no QG")
	case errors.Is(e, deviceauth.ErrInstallPlanUnavailable):
		problem(w, 503, "installation_plan_unavailable", "Plano indisponível para instalação; consulte o responsável no QG")
	case errors.Is(e, installprotocol.ErrInvalid):
		problem(w, 400, "invalid_installation_request", "Revise o código de pareamento")
	default:
		problem(w, 503, "installation_central_unavailable", "Central indisponível; tente novamente mais tarde")
	}
}

// NewDeviceInstallationHandler exposes only authenticated updater presence and
// immutable receipts, never agent health or service/ERP commands. The caller
// must explicitly enable the capability after its forward migration is present.
func NewDeviceInstallationHandler(service *deviceauth.Service, trusted []netip.Prefix) (*DeviceIngress, error) {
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
			problem(w, 429, "updater_observation_limited", "Aguarde antes da próxima observação")
		case errors.Is(e, installprotocol.ErrInvalid):
			problem(w, 400, "invalid_updater_observation", "Revise o protocolo de instalação")
		default:
			problem(w, 503, "updater_observation_unconfirmed", "Preserve a observação original e consulte o recibo; não repita escritas incertas")
		}
	}
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fail := fail
			if r.URL.Path == "/v1/devices/install/prevalidate" {
				fail = prevalidateFailure
			}
			w.Header().Set("X-CRMF-Updater-Protocol", "1")
			for _, name := range []string{"Origin", "Referer", "Cookie", "Proxy-Authorization", "Content-Encoding", "Range", "Content-Range", "Idempotency-Key"} {
				if len(r.Header.Values(name)) != 0 {
					problem(w, 403, "machine_transport_required", "Use somente o protocolo de dispositivo")
					return
				}
			}
			if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || len(r.TransferEncoding) != 0 || len(r.Trailer) != 0 {
				fail(w, installprotocol.ErrInvalid)
				return
			}
			if r.URL.Path == "/v1/devices/install/prevalidate" && r.Method == http.MethodPost {
				if len(r.Header.Values("Authorization")) != 0 {
					fail(w, deviceauth.ErrDenied)
					return
				}
				next.ServeHTTP(w, r)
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
	router.Post("/v1/devices/install/prevalidate", func(w http.ResponseWriter, r *http.Request) {
		fail := prevalidateFailure
		var in struct {
			Code string `json:"code"`
		}
		if r.ContentLength < 1 || r.ContentLength > 128 {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		if !decodeRequiredJSON(w, r, &in, []string{"code"}, "invalid_device_request", "Revise o código de pareamento") {
			return
		}
		ip, e := sourceIP(r, trusted)
		if e != nil {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		d, e := service.PrevalidateInstallation(r.Context(), ip, in.Code)
		if e != nil {
			fail(w, e)
			return
		}
		w.Header().Set("X-CRMF-Installer-Protocol", "1")
		writeJSON(w, http.StatusOK, d)
	})
	router.Post("/v1/devices/updater/heartbeats", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength < 1 || r.ContentLength > 8192 || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/json" {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		data, e := io.ReadAll(io.LimitReader(r.Body, 8193))
		if e != nil {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		h, e := installprotocol.DecodeHeartbeat(data)
		if e != nil {
			fail(w, e)
			return
		}
		receipt, e := service.InstallationHeartbeat(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), h)
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, http.StatusOK, receipt)
	})
	router.Get("/v1/devices/updater/heartbeats/{observation_id}", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 || len(r.Header.Values("Content-Type")) != 0 {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		observation := deviceID(chi.URLParam(r, "observation_id"))
		if observation == uuid.Nil {
			fail(w, installprotocol.ErrInvalid)
			return
		}
		receipt, missing, e := service.InstallationReceipt(r.Context(), strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), observation)
		if e != nil {
			fail(w, e)
			return
		}
		if missing != nil {
			writeJSON(w, http.StatusNotFound, missing)
			return
		}
		writeJSON(w, http.StatusOK, receipt)
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) { problem(w, 404, "not_found", "Recurso não encontrado") })
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		problem(w, 405, "method_not_allowed", "Método não permitido")
	})
	return NewDeviceInstallationIngress(router, trusted)
}
