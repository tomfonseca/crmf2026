package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
)

type InvitationBackend interface {
	Create(context.Context, string, auth.InviteInput) (auth.InviteReceipt, error)
}

func (h *handler) CreateNetworkInvitation(w http.ResponseWriter, r *http.Request, _ appcontract.CreateNetworkInvitationParams) {
	if h.auth == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return
	}
	if h.auth.Invitations == nil {
		problem(w, 503, "invitations_unavailable", "Convites indisponíveis neste ambiente")
		return
	}
	if r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
		problem(w, 400, "invalid_request", "Use a sessão do navegador sem seletores adicionais")
		return
	}
	var in auth.InviteInput
	if !decodeInvitationJSON(w, r, &in) {
		return
	}
	token, err := readCookie(r, auth.Tenant, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	receipt, err := h.auth.Invitations.Create(r.Context(), token, in)
	switch {
	case errors.Is(err, auth.ErrInviteInput):
		problem(w, 400, "invalid_invitation", "Revise os dados e use somente destinatário descartável UUID@example.invalid")
	case errors.Is(err, auth.ErrInviteConflict):
		problem(w, 409, "invitation_conflict", "O convite conflita com o estado atual; atualize a lista antes de tentar novamente")
	case errors.Is(err, auth.ErrUserQuota):
		problem(w, 409, "plan_limit", "Limite de usuários do plano atingido")
	case err != nil:
		h.authError(w, err)
	default:
		writeJSON(w, 201, receipt)
	}
}
