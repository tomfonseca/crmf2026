package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/installprotocol"
)

func TestPrevalidateFailureUsesSafeInstallationTitles(t *testing.T) {
	for _, tt := range []struct {
		err         error
		status      int
		kind, title string
	}{
		{deviceauth.ErrDenied, 401, "installation_code_rejected", "Código inválido ou expirado"},
		{deviceauth.ErrRate, 429, "installation_attempts_limited", "Limite de tentativas"},
		{deviceauth.ErrInstallStoreUnavailable, 409, "installation_store_unavailable", "Loja indisponível"},
		{deviceauth.ErrInstallPlanUnavailable, 503, "installation_plan_unavailable", "Plano indisponível"},
		{installprotocol.ErrInvalid, 400, "invalid_installation_request", "Revise o código"},
		{deviceauth.ErrUnavailable, 503, "installation_central_unavailable", "Central indisponível"},
		{errors.New("private database details"), 503, "installation_central_unavailable", "Central indisponível"},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			w := httptest.NewRecorder()
			prevalidateFailure(w, fmt.Errorf("private proof: %w", tt.err))
			var p struct {
				Type, Title string
				Status      int
			}
			if json.Unmarshal(w.Body.Bytes(), &p) != nil || w.Code != tt.status || p.Status != tt.status || p.Type != tt.kind || !strings.Contains(p.Title, tt.title) {
				t.Fatalf("wrong problem: %d %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "observation") {
				t.Fatal("unsafe or unrelated problem")
			}
			if tt.status == 429 && w.Header().Get("Retry-After") != "60" {
				t.Fatal("missing retry delay")
			}
		})
	}
}
