package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/app"
	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type DashboardBackend interface {
	Read(context.Context, string, string, uuid.UUID) (app.DashReport, error)
}

func (h *handler) GetDashReport(w http.ResponseWriter, r *http.Request, _ appcontract.GetDashReportParams) {
	if h.auth == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if h.auth.Dashboard == nil {
		problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		return
	}
	if r.Header.Get("Authorization") != "" {
		problem(w, 400, "unsupported_credentials", "Use a sessão do navegador")
		return
	}
	token, err := readCookie(r, auth.Tenant, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	ctx, err := h.auth.Backend.Authenticate(r.Context(), token, auth.Tenant)
	if err != nil {
		h.authError(w, err)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		problem(w, 400, "invalid_request", "Filtros inválidos")
		return
	}
	for key, values := range query {
		if (key != "from" && key != "to" && key != "store") || len(values) != 1 {
			problem(w, 400, "invalid_request", "Filtros inválidos")
			return
		}
	}
	if _, _, err = app.ParseDashboardDates(query.Get("from"), query.Get("to")); err != nil {
		problem(w, 400, "invalid_request", "Período inválido")
		return
	}
	var store uuid.UUID
	if query.Has("store") {
		store, err = uuid.Parse(query.Get("store"))
		if err != nil || store == uuid.Nil || store.String() != query.Get("store") {
			problem(w, 400, "invalid_request", "Loja inválida")
			return
		}
	}
	if r.Header.Get("Content-Encoding") != "" {
		problem(w, 400, "invalid_request", "Corpo não permitido")
		return
	}
	if r.Body != nil {
		var buf [1]byte
		n, e := r.Body.Read(buf[:])
		if n != 0 || e != io.EOF {
			problem(w, 400, "invalid_request", "Corpo não permitido")
			return
		}
	}
	report, err := h.auth.Dashboard.Read(ctx, query.Get("from"), query.Get("to"), store)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrDashboardFilter):
			problem(w, 400, "invalid_request", "Filtros inválidos")
		case errors.Is(err, auth.ErrStoreNotFound):
			problem(w, 404, "not_found", "Loja não encontrada")
		case errors.Is(err, app.ErrModuleNotInPlan):
			problem(w, 403, "module_not_in_plan", "Módulo indisponível")
		case errors.Is(err, app.ErrPlanUnavailable), errors.Is(err, app.ErrInvalidPlan):
			problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		default:
			h.authError(w, err)
		}
		return
	}
	writeJSON(w, 200, report)
}

type DashTodayBackend interface {
	Read(context.Context, uuid.UUID) (app.DashToday, error)
}

// GetDashToday mirrors GetDashReport's strictness: browser session only, no
// body, and only the optional single "store" query parameter.
func (h *handler) GetDashToday(w http.ResponseWriter, r *http.Request, _ appcontract.GetDashTodayParams) {
	if h.auth == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if h.auth.DashToday == nil {
		problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		return
	}
	if r.Header.Get("Authorization") != "" {
		problem(w, 400, "unsupported_credentials", "Use a sessão do navegador")
		return
	}
	token, err := readCookie(r, auth.Tenant, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	ctx, err := h.auth.Backend.Authenticate(r.Context(), token, auth.Tenant)
	if err != nil {
		h.authError(w, err)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		problem(w, 400, "invalid_request", "Filtros inválidos")
		return
	}
	for key, values := range query {
		if key != "store" || len(values) != 1 {
			problem(w, 400, "invalid_request", "Filtros inválidos")
			return
		}
	}
	var store uuid.UUID
	if query.Has("store") {
		store, err = uuid.Parse(query.Get("store"))
		if err != nil || store == uuid.Nil || store.String() != query.Get("store") {
			problem(w, 400, "invalid_request", "Loja inválida")
			return
		}
	}
	if r.Header.Get("Content-Encoding") != "" {
		problem(w, 400, "invalid_request", "Corpo não permitido")
		return
	}
	if r.Body != nil {
		var buf [1]byte
		n, e := r.Body.Read(buf[:])
		if n != 0 || e != io.EOF {
			problem(w, 400, "invalid_request", "Corpo não permitido")
			return
		}
	}
	report, err := h.auth.DashToday.Read(ctx, store)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrStoreNotFound):
			problem(w, 404, "not_found", "Loja não encontrada")
		case errors.Is(err, app.ErrModuleNotInPlan):
			problem(w, 403, "module_not_in_plan", "Módulo indisponível")
		case errors.Is(err, app.ErrPlanUnavailable), errors.Is(err, app.ErrInvalidPlan):
			problem(w, 503, "dashboard_unavailable", "Indicadores indisponíveis")
		default:
			h.authError(w, err)
		}
		return
	}
	writeJSON(w, 200, report)
}
