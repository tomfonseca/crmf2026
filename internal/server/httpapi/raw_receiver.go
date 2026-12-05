package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/server/rawreceive"
	"github.com/crmf/crmf/internal/server/salesingest"
	"github.com/go-chi/chi/v5"
)

// NewRawReceiverHandler is a separate, explicitly constructed machine surface.
// It is never mounted in human routers. The opt-in devices runtime runs it behind
// NewDeviceServer's bounded native listener (or equivalent tested TLS ingress).
func NewRawReceiverHandler(service *rawreceive.Service, trusted []netip.Prefix) (*DeviceIngress, error) {
	return newSalesReceiverHandler(service, nil, trusted)
}

// NewSalesReceiverHandler explicitly enables processing on the machine listener.
func NewSalesReceiverHandler(service *rawreceive.Service, processor *salesingest.Receiver, trusted []netip.Prefix) (*DeviceIngress, error) {
	if processor == nil {
		return nil, ErrDeviceIngress
	}
	return newSalesReceiverHandler(service, processor, trusted)
}
func newSalesReceiverHandler(service *rawreceive.Service, processor *salesingest.Receiver, trusted []netip.Prefix) (*DeviceIngress, error) {
	if service == nil {
		return nil, ErrDeviceIngress
	}
	router := chi.NewRouter()
	fail := func(w http.ResponseWriter, e error) {
		switch {
		case errors.Is(e, deviceauth.ErrDenied):
			problem(w, 401, "device_proof_invalid", "Credencial de dispositivo inválida")
		case errors.Is(e, rawreceive.ErrInvalid), errors.Is(e, salesingest.ErrBatch):
			problem(w, 400, "invalid_raw_request", "Revise a solicitação de recepção")
		case errors.Is(e, salesingest.ErrTenantUpgrade):
			problem(w, 503, "tenant_upgrade_required", "Delta requer atualização da rede para tenant 00004 pelo provisionamento autorizado")
		case errors.Is(e, rawreceive.ErrDenied):
			problem(w, 403, "raw_policy_denied", "Recepção fora do perfil habilitado; preserve o lote local")
		case errors.Is(e, rawreceive.ErrNotFound):
			problem(w, 404, "raw_not_found", "Reserva não encontrada para este dispositivo")
		case errors.Is(e, rawreceive.ErrConflict), errors.Is(e, salesingest.ErrConflict):
			problem(w, 409, "raw_conflict", "Consulte o estado explicitamente; não repita o envio")
		case errors.Is(e, rawreceive.ErrLimit), errors.Is(e, deviceauth.ErrRate):
			problem(w, 429, "raw_budget_exhausted", "Limite atingido; preserve o lote local, sem repetição automática")
		default:
			problem(w, 503, "raw_unconfirmed", "Resultado não confirmado; preserve o lote local e consulte o estado explicitamente, sem repetir escritas")
		}
	}
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, name := range []string{"Origin", "Referer", "Cookie", "Proxy-Authorization", "Content-Encoding", "Range", "Content-Range"} {
				if len(r.Header.Values(name)) != 0 {
					problem(w, 403, "machine_transport_required", "Use apenas o protocolo de dispositivo")
					return
				}
			}
			if r.URL.RawQuery != "" || r.URL.ForceQuery {
				problem(w, 400, "invalid_request", "Seletores adicionais não são aceitos")
				return
			}
			if len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") || len(r.Header.Get("Authorization")) > 8192 || len(r.Header.Get("Authorization")) <= 7 {
				fail(w, deviceauth.ErrDenied)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	token := func(r *http.Request) string { return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") }
	output := func(w http.ResponseWriter, status int, result rawreceive.Status, e error) {
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, status, result)
	}
	router.Get("/v1/devices/capture-authorization", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 || len(r.Header.Values("Idempotency-Key")) != 0 {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		if processor == nil {
			fail(w, rawreceive.ErrDenied)
			return
		}
		result, e := processor.CaptureAuthorization(r.Context(), token(r))
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	if processor != nil {
		router.Post("/v1/batches/cold", func(w http.ResponseWriter, r *http.Request) {
			if processor.Cold() == nil {
				fail(w, rawreceive.ErrDenied)
				return
			}
			h := r.Header.Get("X-CRMF-Announcement")
			if len(r.Header.Values("X-CRMF-Announcement")) != 1 || len(h) > base64.RawURLEncoding.EncodedLen(batchmeta.MaxMetadataBytes) || len(r.Header.Values("Idempotency-Key")) != 1 || deviceID(r.Header.Get("Idempotency-Key")).String() != r.Header.Get("Idempotency-Key") || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength < 1 || r.ContentLength > rawreceive.MaxInlineBytes {
				fail(w, rawreceive.ErrInvalid)
				return
			}
			b, e := base64.RawURLEncoding.Strict().DecodeString(h)
			if e != nil || base64.RawURLEncoding.EncodeToString(b) != h {
				fail(w, rawreceive.ErrInvalid)
				return
			}
			a, e := batchmeta.Decode(bytes.NewReader(b))
			if e != nil || a.Version != 3 {
				fail(w, rawreceive.ErrInvalid)
				return
			}
			result, e := processor.Cold().Receive(r.Context(), token(r), deviceID(r.Header.Get("Idempotency-Key")), a, http.MaxBytesReader(w, r.Body, rawreceive.MaxInlineBytes))
			if errors.Is(e, rawreceive.ErrConflict) {
				problem(w, 409, "conflict", "Parte cold conflita com a identidade já recebida")
				return
			}
			if e != nil {
				fail(w, e)
				return
			}
			writeJSON(w, 202, result)
		})
		router.Get("/v1/batches/cold/{day}/{generation}", func(w http.ResponseWriter, r *http.Request) {
			if processor.Cold() == nil {
				fail(w, rawreceive.ErrDenied)
				return
			}
			if r.ContentLength != 0 || len(r.Header.Values("Idempotency-Key")) != 0 {
				fail(w, rawreceive.ErrInvalid)
				return
			}
			result, e := processor.Cold().Receipt(r.Context(), token(r), chi.URLParam(r, "day"), chi.URLParam(r, "generation"))
			if e != nil {
				fail(w, e)
				return
			}
			// Old clients validate an exact two-field rejection receipt.
			if len(r.Header.Values("X-CRMF-Cold-Validation")) != 1 || r.Header.Get("X-CRMF-Cold-Validation") != "1" {
				result.Validation = nil
			}
			writeJSON(w, 200, result)
		})
	}
	router.Post("/v1/batches/inline", func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("X-CRMF-Announcement")
		if len(r.Header.Values("X-CRMF-Announcement")) != 1 || len(header) > base64.RawURLEncoding.EncodedLen(batchmeta.MaxMetadataBytes) || len(r.Header.Values("Idempotency-Key")) != 1 || deviceID(r.Header.Get("Idempotency-Key")).String() != r.Header.Get("Idempotency-Key") || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength == 0 || r.ContentLength > rawreceive.MaxInlineBytes {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		metadata, e := base64.RawURLEncoding.Strict().DecodeString(header)
		if e != nil || base64.RawURLEncoding.EncodeToString(metadata) != header {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		a, e := batchmeta.Decode(bytes.NewReader(metadata))
		canonical, _ := json.Marshal(a)
		if e != nil || !bytes.Equal(metadata, canonical) {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		if processor == nil {
			fail(w, rawreceive.ErrDenied)
			return
		}
		result, e := processor.Inline(r.Context(), token(r), deviceID(r.Header.Get("Idempotency-Key")), bytes.NewReader(metadata), http.MaxBytesReader(w, r.Body, rawreceive.MaxInlineBytes))
		if e != nil {
			fail(w, e)
			return
		}
		writeJSON(w, 200, result)
	})
	router.Post("/v1/batches", func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Idempotency-Key")) != 1 || deviceID(r.Header.Get("Idempotency-Key")).String() != r.Header.Get("Idempotency-Key") || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/json" {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		result, e := service.Reserve(r.Context(), token(r), deviceID(r.Header.Get("Idempotency-Key")), r.Body)
		output(w, 201, result, e)
	})
	inspect := func(byRequest bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength != 0 || len(r.Header.Values("Idempotency-Key")) != 0 {
				fail(w, rawreceive.ErrInvalid)
				return
			}
			id := deviceID(chi.URLParam(r, "id"))
			result, e := service.Inspect(r.Context(), token(r), id, byRequest)
			output(w, 200, result, e)
		}
	}
	router.Get("/v1/batches/by-request/{id}", inspect(true))
	router.Get("/v1/batches/{id}", inspect(false))
	router.Put("/v1/batches/{id}/content", func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength < 1 || r.ContentLength > rawreceive.MaxBytes || len(r.Header.Values("Idempotency-Key")) != 0 {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		result, e := service.Upload(r.Context(), token(r), deviceID(chi.URLParam(r, "id")), r.Body)
		output(w, 200, result, e)
	})
	router.Post("/v1/batches/{id}/complete", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 || len(r.Header.Values("Idempotency-Key")) != 0 {
			fail(w, rawreceive.ErrInvalid)
			return
		}
		result, e := service.Complete(r.Context(), token(r), deviceID(chi.URLParam(r, "id")))
		output(w, 200, result, e)
	})
	if processor != nil {
		processing := func(write bool) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if r.ContentLength != 0 || len(r.Header.Values("Idempotency-Key")) != 0 {
					fail(w, rawreceive.ErrInvalid)
					return
				}
				id := deviceID(chi.URLParam(r, "id"))
				if write {
					if _, e := processor.Process(r.Context(), token(r), id); e != nil {
						fail(w, e)
						return
					}
				}
				result, e := processor.Inspect(r.Context(), token(r), id)
				if e != nil {
					fail(w, e)
					return
				}
				writeJSON(w, 200, result)
			}
		}
		router.Post("/v1/batches/{id}/processing", processing(true))
		router.Get("/v1/batches/{id}/processing", processing(false))
	}
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) { problem(w, 404, "not_found", "Recurso não encontrado") })
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		problem(w, 405, "method_not_allowed", "Método não permitido")
	})
	return newDeviceIngress(router, trusted, DefaultDeviceIngressLimits(), rawreceive.MaxBytes)
}
