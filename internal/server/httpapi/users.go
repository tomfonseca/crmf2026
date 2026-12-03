package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

type NetworkUserBackend interface {
	NetworkUsers(context.Context, string, uuid.UUID) (auth.NetworkUserPage, error)
}

func (h *handler) ListNetworkUsers(w http.ResponseWriter, r *http.Request, _ appcontract.ListNetworkUsersParams) {
	if h.auth == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	b, ok := h.auth.Backend.(NetworkUserBackend)
	if !ok {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if r.Header.Get("Authorization") != "" {
		problem(w, 400, "unsupported_credentials", "Use a sessão do navegador")
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		problem(w, 400, "invalid_request", "Parâmetro inválido")
		return
	}
	var after uuid.UUID
	for key, values := range query {
		if key != "after" || len(values) != 1 {
			problem(w, 400, "invalid_request", "Parâmetro inválido")
			return
		}
		after, err = uuid.Parse(values[0])
		if err != nil || after == uuid.Nil || after.String() != values[0] {
			problem(w, 400, "invalid_request", "Referência inválida")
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
	token, err := readCookie(r, auth.Tenant, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	page, err := b.NetworkUsers(r.Context(), token, after)
	if err != nil {
		h.authError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
