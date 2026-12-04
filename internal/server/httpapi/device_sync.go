package httpapi

import (
	"context"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type DeviceSyncBackend interface {
	DeviceOverview(context.Context, app.DeviceOverviewFilter) (app.DeviceOverview, error)
	DeviceSync(context.Context, uuid.UUID, uuid.UUID) (app.DeviceSyncDetail, error)
}

func (h *handler) GetHQDeviceOverview(w http.ResponseWriter, r *http.Request, p appcontract.GetHQDeviceOverviewParams) {
	ctx, b, ok := h.deviceAdminContext(w, r, false)
	if !ok {
		return
	}
	backend, ok := b.(DeviceSyncBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	query, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		h.storeError(w, app.ErrStoreInvalid)
		return
	}
	for k, v := range query {
		if len(v) != 1 || k != "tenant_id" && k != "q" && k != "status" && k != "cursor" {
			h.storeError(w, app.ErrStoreInvalid)
			return
		}
	}
	f := app.DeviceOverviewFilter{TenantID: p.TenantId}
	if p.Q != nil {
		f.Query = *p.Q
	}
	if p.Status != nil {
		f.Status = string(*p.Status)
	}
	if p.Cursor != nil {
		f.Cursor = *p.Cursor
	}
	out, e := backend.DeviceOverview(ctx, f)
	if e != nil {
		h.storeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}
func (h *handler) GetHQDeviceSync(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID) {
	ctx, b, ok := h.deviceAdminContext(w, r, false)
	if !ok {
		return
	}
	backend, ok := b.(DeviceSyncBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if r.URL.RawQuery != "" {
		h.storeError(w, app.ErrStoreInvalid)
		return
	}
	out, e := backend.DeviceSync(ctx, id, deviceID)
	if e != nil {
		h.storeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}
