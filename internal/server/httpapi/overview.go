package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type OverviewBackend interface {
	Read(context.Context, string, string, []uuid.UUID) (app.Overview, error)
}

func (h *handler) GetDashOverview(w http.ResponseWriter, r *http.Request, _ appcontract.GetDashOverviewParams) {
	if h.auth == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if h.auth.Overview == nil {
		problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		return
	}
	if r.Header.Get("Authorization") != "" {
		problem(w, 400, "unsupported_credentials", "Use a sessão do navegador")
		return
	}
	token, e := readCookie(r, auth.Tenant, false)
	if e != nil {
		h.authError(w, e)
		return
	}
	ctx, e := h.auth.Backend.Authenticate(r.Context(), token, auth.Tenant)
	if e != nil {
		h.authError(w, e)
		return
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		problem(w, 400, "invalid_request", "Filtros inválidos")
		return
	}
	for k, v := range q {
		if (k != "from" && k != "to" && k != "stores") || len(v) != 1 {
			problem(w, 400, "invalid_request", "Filtros inválidos")
			return
		}
	}
	if app.ParseOverviewDates(q.Get("from"), q.Get("to")) != nil {
		problem(w, 400, "invalid_request", "Informe um período dentro do mesmo mês")
		return
	}
	stores := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	if q.Has("stores") {
		values := strings.Split(q.Get("stores"), ",")
		if len(values) > 100 {
			problem(w, 400, "invalid_request", "Lojas inválidas")
			return
		}
		for _, v := range values {
			id, err := uuid.Parse(v)
			if err != nil || id == uuid.Nil || id.String() != v || seen[id] {
				problem(w, 400, "invalid_request", "Lojas inválidas")
				return
			}
			seen[id] = true
			stores = append(stores, id)
		}
	}
	if r.Header.Get("Content-Encoding") != "" {
		problem(w, 400, "invalid_request", "Corpo não permitido")
		return
	}
	if r.Body != nil {
		var b [1]byte
		n, err := r.Body.Read(b[:])
		if n != 0 || err != io.EOF {
			problem(w, 400, "invalid_request", "Corpo não permitido")
			return
		}
	}
	result, e := h.auth.Overview.Read(ctx, q.Get("from"), q.Get("to"), stores)
	if e != nil {
		switch {
		case errors.Is(e, app.ErrDashboardFilter):
			problem(w, 400, "invalid_request", "Filtros inválidos")
		case errors.Is(e, auth.ErrStoreNotFound):
			problem(w, 404, "not_found", "Loja não encontrada")
		case errors.Is(e, app.ErrModuleNotInPlan):
			problem(w, 403, "module_not_in_plan", "Módulo indisponível")
		case errors.Is(e, app.ErrPlanUnavailable), errors.Is(e, app.ErrInvalidPlan):
			problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		default:
			h.authError(w, e)
		}
		return
	}
	writeJSON(w, 200, result)
}
