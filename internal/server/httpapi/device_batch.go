package httpapi

import (
	"context"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/google/uuid"
	"net/http"
)

type DeviceBatchBackend interface {
	DeviceBatch(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (app.DeviceBatchDetail, error)
}

func (h *handler) GetHQDeviceBatch(w http.ResponseWriter, r *http.Request, id, deviceID, batchID uuid.UUID) {
	ctx, b, ok := h.deviceAdminContext(w, r, false)
	if !ok {
		return
	}
	backend, ok := b.(DeviceBatchBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if r.URL.RawQuery != "" {
		h.storeError(w, app.ErrStoreInvalid)
		return
	}
	out, e := backend.DeviceBatch(ctx, id, deviceID, batchID)
	if e != nil {
		h.storeError(w, e)
		return
	}
	writeJSON(w, 200, out)
}
