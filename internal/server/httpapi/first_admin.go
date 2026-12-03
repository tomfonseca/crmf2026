package httpapi

import (
	"errors"
	"net/http"

	"github.com/crmf/crmf/internal/server/auth"
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"github.com/google/uuid"
)

func (h *handler) firstAdminAvailable(w http.ResponseWriter, r *http.Request) bool {
	if h.auth == nil || h.auth.FirstAdmins == nil {
		problem(w, 404, "not_found", "Recurso não encontrado")
		return false
	}
	if r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" || r.URL.ForceQuery || (r.Method == "GET" && (r.ContentLength != 0 || len(r.TransferEncoding) > 0 || r.Header.Get("Content-Encoding") != "")) {
		problem(w, 400, "invalid_request", "Use o fluxo assistido sem seletores adicionais")
		return false
	}
	return true
}
func (h *handler) firstAdminError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInviteInput):
		problem(w, 400, "invalid_admission", "Revise o nome e o e-mail do destinatário")
	case errors.Is(err, auth.ErrInviteConflict):
		problem(w, 409, "admission_conflict", "Estado alterado ou identidade já existente. Confira o estado antes de emitir novamente")
	case errors.Is(err, auth.ErrFirstAdminProof):
		problem(w, 400, "admission_proof_invalid", "Link inválido, expirado ou indisponível")
	case errors.Is(err, auth.ErrRecentMFA):
		problem(w, 403, "recent_mfa_required", "Saia e entre novamente no QG com MFA para emitir o primeiro acesso")
	case errors.Is(err, auth.ErrUserQuota):
		problem(w, 409, "plan_limit", "Limite de usuários do plano atingido")
	default:
		h.accountError(w, err)
	}
}
func (h *handler) GetFirstAdmin(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if !h.firstAdminAvailable(w, r) {
		return
	}
	token, err := readCookie(r, auth.Platform, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	state, err := h.auth.FirstAdmins.State(r.Context(), token, id)
	if err != nil {
		h.firstAdminError(w, err)
		return
	}
	writeJSON(w, 200, state)
}
func (h *handler) IssueFirstAdmin(w http.ResponseWriter, r *http.Request, id uuid.UUID, _ appcontract.IssueFirstAdminParams) {
	if !h.firstAdminAvailable(w, r) {
		return
	}
	var in auth.FirstAdminInput
	if !decodeRequiredJSON(w, r, &in, []string{"name", "email", "expected_revision"}, "invalid_admission", "Revise os dados do primeiro acesso") {
		return
	}
	token, err := readCookie(r, auth.Platform, false)
	if err != nil {
		h.authError(w, err)
		return
	}
	receipt, err := h.auth.FirstAdmins.Issue(r.Context(), token, id, in)
	if err != nil {
		h.firstAdminError(w, err)
		return
	}
	writeJSON(w, 201, receipt)
}
func (h *handler) AcceptFirstAdmin(w http.ResponseWriter, r *http.Request, _ appcontract.AcceptFirstAdminParams) {
	if !h.firstAdminAvailable(w, r) {
		return
	}
	var in appcontract.PasswordResetInput
	if !decodeRequiredJSON(w, r, &in, []string{"token", "new_password"}, "invalid_request", "Revise os dados do primeiro acesso") {
		return
	}
	ip, err := sourceIP(r, h.auth.TrustedProxies)
	if err != nil {
		problem(w, 400, "invalid_peer", "Origem inválida")
		return
	}
	if err = h.auth.FirstAdmins.Accept(r.Context(), in.Token, in.NewPassword, ip); err != nil {
		h.firstAdminError(w, err)
		return
	}
	// A proof is not a browser session or MFA. The recipient must log in normally.
	setAuthCookie(w, auth.Tenant, false, "")
	setAuthCookie(w, auth.Tenant, true, "")
	w.WriteHeader(http.StatusNoContent)
}
