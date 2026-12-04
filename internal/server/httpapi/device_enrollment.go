package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type deviceEnrollmentBackend interface {
	DeviceRegistrations(context.Context, uuid.UUID, uuid.UUID) (app.DeviceRegistrationPage, error)
	CreateDeviceEnrollment(context.Context, uuid.UUID, app.DeviceEnrollmentInput) (app.DeviceEnrollmentReceipt, error)
	DeviceSetupProfile(context.Context, uuid.UUID, uuid.UUID) (app.DeviceSetupProfile, error)
}

func (h *handler) enrollmentContext(w http.ResponseWriter, r *http.Request, write bool) (context.Context, deviceEnrollmentBackend, bool) {
	ctx, ok := h.storeContext(w, r, write)
	if !ok {
		return nil, nil, false
	}
	b, ok := h.auth.Stores.(deviceEnrollmentBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return nil, nil, false
	}
	if r.URL.ForceQuery || r.Header.Get("Content-Encoding") != "" {
		problem(w, 400, "invalid_request", "Requisição inválida")
		return nil, nil, false
	}
	return ctx, b, true
}
func (h *handler) enrollmentError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, app.ErrDeviceEnrollmentConflict):
		problem(w, 409, "device_enrollment_conflict", "A loja já possui um extrator ativo ou cadastro aguardando pareamento. Preserve o dispositivo existente.")
	case errors.Is(e, app.ErrDeviceDeliveryUnavailable):
		problem(w, 503, "device_delivery_unavailable", "Envio de instruções indisponível. Nenhum dispositivo foi criado.")
	default:
		h.storeError(w, e)
	}
}
func (h *handler) ListHQDeviceRegistrations(w http.ResponseWriter, r *http.Request, id uuid.UUID, p appcontract.ListHQDeviceRegistrationsParams) {
	ctx, b, ok := h.enrollmentContext(w, r, false)
	if !ok {
		return
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	after := uuid.Nil
	if p.After != nil {
		after = *p.After
	}
	if e != nil || (len(values) > 0 && (len(values) != 1 || len(values["after"]) != 1 || after == uuid.Nil || values.Get("after") != after.String())) || r.ContentLength != 0 {
		problem(w, 400, "invalid_request", "Filtro inválido")
		return
	}
	page, e := b.DeviceRegistrations(ctx, id, after)
	if e != nil {
		h.enrollmentError(w, e)
		return
	}
	writeJSON(w, 200, page)
}
func (h *handler) CreateHQDeviceRegistration(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ appcontract.CreateHQDeviceRegistrationParams) {
	ctx, b, ok := h.enrollmentContext(w, r, true)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || r.ContentLength > 2048 {
		problem(w, 400, "invalid_request", "Cadastro inválido")
		return
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 2049))
	if e != nil || len(raw) > 2048 || !enrollmentObject(raw) {
		problem(w, 400, "invalid_request", "Cadastro inválido")
		return
	}
	var in app.DeviceEnrollmentInput
	if json.Unmarshal(raw, &in) != nil {
		problem(w, 400, "invalid_request", "Cadastro inválido")
		return
	}
	result, e := b.CreateDeviceEnrollment(ctx, id, in)
	if e != nil {
		h.enrollmentCreationError(ctx, w, e)
		return
	}
	writeJSON(w, 201, result)
}
func enrollmentObject(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		key, ok := t.(string)
		if e != nil || !ok || seen[key] || (key != "name" && key != "store_version" && key != "send_email" && key != "copy_network" && key != "source_store") {
			return false
		}
		seen[key] = true
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || !seen["name"] || !seen["store_version"] || !seen["send_email"] || !seen["copy_network"] {
		return false
	}
	_, e = d.Token()
	return e == io.EOF
}
func (h *handler) GetHQDeviceSetupProfile(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID) {
	ctx, b, ok := h.enrollmentContext(w, r, false)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		problem(w, 400, "invalid_request", "Requisição inválida")
		return
	}
	p, e := b.DeviceSetupProfile(ctx, id, deviceID)
	if e != nil {
		h.enrollmentError(w, e)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="CRMF-dispositivo-`+deviceID.String()+`.json"`)
	writeJSON(w, 200, p)
}
