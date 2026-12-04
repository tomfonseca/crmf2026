package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type DeviceAdminBackend interface {
	ListDevices(context.Context, uuid.UUID, uuid.UUID) (app.StoreDevicePage, error)
	RevokeDevice(context.Context, uuid.UUID, uuid.UUID) error
}

func (h *handler) deviceAdminContext(w http.ResponseWriter, r *http.Request, write bool) (context.Context, DeviceAdminBackend, bool) {
	ctx, ok := h.storeContext(w, r, write)
	if !ok {
		return nil, nil, false
	}
	b, ok := h.auth.Stores.(DeviceAdminBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return nil, nil, false
	}
	if r.URL.ForceQuery || r.Header.Get("Content-Encoding") != "" {
		problem(w, 400, "invalid_request", "Parâmetro ou corpo não permitido")
		return nil, nil, false
	}
	if r.Body != nil {
		var buf [1]byte
		n, e := r.Body.Read(buf[:])
		if n != 0 || e != io.EOF {
			problem(w, 400, "invalid_request", "Corpo não permitido")
			return nil, nil, false
		}
	}
	return ctx, b, true
}
func (h *handler) ListHQStoreDevices(w http.ResponseWriter, r *http.Request, id uuid.UUID, p appcontract.ListHQStoreDevicesParams) {
	ctx, b, ok := h.deviceAdminContext(w, r, false)
	if !ok {
		return
	}
	query, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		problem(w, 400, "invalid_request", "Filtro inválido")
		return
	}
	for key, values := range query {
		if key != "after" || len(values) != 1 || p.After == nil || p.After.String() != values[0] || *p.After == uuid.Nil {
			problem(w, 400, "invalid_request", "Filtro inválido")
			return
		}
	}
	after := uuid.Nil
	if p.After != nil {
		after = *p.After
	}
	page, e := b.ListDevices(ctx, id, after)
	if e != nil {
		h.storeError(w, e)
		return
	}
	result := struct {
		Items []appcontract.StoreDevice `json:"items"`
		Next  *uuid.UUID                `json:"next_cursor,omitempty"`
	}{Items: make([]appcontract.StoreDevice, 0, len(page.Items))}
	for _, d := range page.Items {
		result.Items = append(result.Items, appcontract.StoreDevice{Name: d.Name, Id: d.ID, StoreId: d.StoreID, Status: appcontract.StoreDeviceStatus(d.Status), PairedAt: d.PairedAt, RevokedAt: d.RevokedAt})
	}
	if page.Next != uuid.Nil {
		result.Next = &page.Next
	}
	writeJSON(w, 200, result)
}
func (h *handler) RevokeHQStoreDevice(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID, _ appcontract.RevokeHQStoreDeviceParams) {
	ctx, b, ok := h.deviceAdminContext(w, r, true)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Filtro não permitido")
		return
	}
	if e := b.RevokeDevice(ctx, id, deviceID); e != nil {
		if errors.Is(e, app.ErrDeviceConflict) {
			problem(w, 409, "device_conflict", "O dispositivo mudou ou já foi revogado. Atualize antes de continuar.")
		} else {
			h.storeError(w, e)
		}
		return
	}
	w.WriteHeader(204)
}
