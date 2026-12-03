package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type salesBatchBackend interface {
	SalesBatches(context.Context, app.SalesBatchFilter) (app.SalesBatchPage, error)
	SalesBatch(context.Context, uuid.UUID) (app.SalesBatch, error)
}

func (h *handler) salesBatchContext(w http.ResponseWriter, r *http.Request) (context.Context, salesBatchBackend, bool) {
	ctx, ok := h.storeContext(w, r, false)
	if !ok {
		return nil, nil, false
	}
	b, ok := h.auth.Stores.(salesBatchBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return nil, nil, false
	}
	if r.ContentLength != 0 {
		problem(w, 400, "invalid_request", "Requisição inválida")
		return nil, nil, false
	}
	return ctx, b, true
}

func (h *handler) salesBatchError(w http.ResponseWriter, e error) {
	if errors.Is(e, app.ErrSalesBatchNotFound) {
		problem(w, 404, "batch_not_found", "Lote não encontrado")
		return
	}
	if errors.Is(e, app.ErrStoreInvalid) {
		problem(w, 400, "invalid_request", "Período inválido. Use no máximo 31 dias.")
		return
	}
	h.storeError(w, e)
}

func (h *handler) ListHQSalesBatches(w http.ResponseWriter, r *http.Request, p appcontract.ListHQSalesBatchesParams) {
	ctx, b, ok := h.salesBatchContext(w, r)
	if !ok {
		return
	}
	query, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		problem(w, 400, "invalid_request", "Filtro inválido")
		return
	}
	for key, values := range query {
		if (key != "from" && key != "to" && key != "tenant_id" && key != "store_id") || len(values) != 1 {
			problem(w, 400, "invalid_request", "Filtro inválido")
			return
		}
	}
	f := app.SalesBatchFilter{From: p.From, To: p.To}
	if p.TenantId != nil {
		if *p.TenantId == uuid.Nil {
			problem(w, 400, "invalid_request", "Rede inválida")
			return
		}
		f.TenantID = *p.TenantId
	}
	if p.StoreId != nil {
		if *p.StoreId == uuid.Nil {
			problem(w, 400, "invalid_request", "Loja inválida")
			return
		}
		f.StoreID = *p.StoreId
	}
	page, e := b.SalesBatches(ctx, f)
	if e != nil {
		h.salesBatchError(w, e)
		return
	}
	writeJSON(w, 200, page)
}

func (h *handler) GetHQSalesBatch(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx, b, ok := h.salesBatchContext(w, r)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Filtro inválido")
		return
	}
	batch, e := b.SalesBatch(ctx, id)
	if e != nil {
		h.salesBatchError(w, e)
		return
	}
	writeJSON(w, 200, batch)
}
