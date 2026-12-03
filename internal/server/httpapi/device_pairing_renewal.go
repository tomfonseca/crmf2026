package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type devicePairingRenewalBackend interface {
	DevicePairing(context.Context, uuid.UUID, uuid.UUID) (app.DevicePairingMetadata, error)
	RenewDevicePairing(context.Context, uuid.UUID, uuid.UUID, app.DevicePairingRenewalInput) (app.DeviceEnrollmentReceipt, error)
}

func (h *handler) GetHQDevicePairing(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID) {
	ctx, _, ok := h.enrollmentContext(w, r, false)
	if !ok {
		return
	}
	b, ok := h.auth.Stores.(devicePairingRenewalBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		problem(w, 400, "invalid_request", "Consulta inválida")
		return
	}
	result, e := b.DevicePairing(ctx, id, deviceID)
	if e != nil {
		h.enrollmentError(w, e)
		return
	}
	writeJSON(w, 200, result)
}
func (h *handler) RenewHQDevicePairing(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID, _ appcontract.RenewHQDevicePairingParams) {
	ctx, _, ok := h.enrollmentContext(w, r, true)
	if !ok {
		return
	}
	b, ok := h.auth.Stores.(devicePairingRenewalBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || r.ContentLength > 512 {
		problem(w, 400, "invalid_request", "Renovação inválida")
		return
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 513))
	if e != nil || len(raw) > 512 || !pairingRenewalObject(raw) {
		problem(w, 400, "invalid_request", "Renovação inválida")
		return
	}
	var in app.DevicePairingRenewalInput
	if json.Unmarshal(raw, &in) != nil {
		problem(w, 400, "invalid_request", "Renovação inválida")
		return
	}
	result, e := b.RenewDevicePairing(ctx, id, deviceID, in)
	if e != nil {
		if errors.Is(e, app.ErrDeviceEnrollmentConflict) {
			h.enrollmentError(w, e)
		} else {
			h.pairingError(w, e)
		}
		return
	}
	writeJSON(w, 201, result)
}
func pairingRenewalObject(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		k, ok := t.(string)
		if e != nil || !ok || seen[k] || (k != "previous_pairing_id" && k != "store_version") {
			return false
		}
		seen[k] = true
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(seen) != 2 {
		return false
	}
	_, e = d.Token()
	return e == io.EOF
}
