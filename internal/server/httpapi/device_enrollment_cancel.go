package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type deviceEnrollmentCanceller interface {
	CancelDeviceEnrollment(context.Context, uuid.UUID, uuid.UUID) error
}

func (h *handler) CancelHQDeviceRegistration(w http.ResponseWriter, r *http.Request, id, deviceID uuid.UUID, _ appcontract.CancelHQDeviceRegistrationParams) {
	// Reuse the strict empty-body gate, including readers whose length is unknown.
	ctx, _, ok := h.deviceAdminContext(w, r, true)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Filtro não permitido")
		return
	}
	b, ok := h.auth.Stores.(deviceEnrollmentCanceller)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if e := b.CancelDeviceEnrollment(ctx, id, deviceID); e != nil {
		h.enrollmentError(w, e)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Keep owner metadata local to the platform enrollment-creation surface; the
// generic enrollment/store error handlers deliberately do not serialize it.
func (h *handler) enrollmentCreationError(ctx context.Context, w http.ResponseWriter, e error) {
	var c *app.SourceStoreTakenError
	if errors.As(e, &c) && app.RequirePlatform(ctx, false) == nil {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(struct {
			appcontract.Problem
			Conflict appcontract.SourceStoreConflict `json:"conflict"`
		}{Problem: appcontract.Problem{Type: "device_enrollment_conflict", Title: "A filial já está vinculada a outra loja desta rede.", Status: 409},
			Conflict: appcontract.SourceStoreConflict{Reason: "source_store_taken", StoreId: c.StoreID, StoreCode: c.StoreCode, StoreName: c.StoreName}})
		return
	}
	h.enrollmentError(w, e)
}
