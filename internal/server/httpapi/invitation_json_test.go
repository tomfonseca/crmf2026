package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/auth"
)

func TestInvitationJSONRejectsAmbiguousGrants(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"role":"network_admin"}]}`, true},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"role":"employee","store_id":"00000000-0000-7000-8000-000000000001","seller_code":"synthetic"}]}`, true},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"role":"employee","role":"network_admin"}]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"Role":"network_admin"}]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"role":"network_admin","tenant_id":"other"}]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[{"role":"network_admin","store_id":null}]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[null]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":null}`, false},
		{`{"email":"synthetic@example.invalid","email":"other@example.invalid","name":"Synthetic","grants":[]}`, false},
		{`{"email":"synthetic@example.invalid","name":"Synthetic","grants":[]} {}`, false},
	} {
		r := httptest.NewRequest("POST", "/v1/users", strings.NewReader(tc.raw))
		r.Header.Set("Content-Type", "application/json")
		var in auth.InviteInput
		if got := decodeInvitationJSON(httptest.NewRecorder(), r, &in); got != tc.valid {
			t.Fatalf("contract expected %v: %s", tc.valid, tc.raw)
		}
	}
}
