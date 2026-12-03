package httpapi

import (
	"context"
	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
	"net/http"
	"net/url"
)

func (h *handler) ListHQStoreFreshness(w http.ResponseWriter, r *http.Request, p appcontract.ListHQStoreFreshnessParams) {
	ctx, ok := h.storeContext(w, r, false)
	if !ok {
		return
	}
	b, ok := h.auth.Stores.(interface {
		StoreFreshness(context.Context, uuid.UUID) (app.StoreFreshnessPage, error)
	})
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || r.ContentLength != 0 {
		problem(w, 400, "invalid_request", "Filtro inválido")
		return
	}
	for k, v := range q {
		if k != "tenant_id" || len(v) != 1 {
			problem(w, 400, "invalid_request", "Filtro inválido")
			return
		}
	}
	tenant := uuid.Nil
	if p.TenantId != nil {
		tenant = *p.TenantId
		if tenant == uuid.Nil {
			problem(w, 400, "invalid_request", "Rede inválida")
			return
		}
	}
	page, e := b.StoreFreshness(ctx, tenant)
	if e != nil {
		h.storeError(w, e)
		return
	}
	writeJSON(w, 200, page)
}
