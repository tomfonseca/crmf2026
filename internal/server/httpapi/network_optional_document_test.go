package httpapi

import (
	"github.com/crmf/crmf/internal/server/httpapi/appcontract"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNetworkDocumentOptionalButNotNullOrMalformedJSON(t *testing.T) {
	for _, test := range []struct {
		extra string
		valid bool
	}{{"", true}, {`,"cnpj":"00000000000191"`, true}, {`,"cnpj":null`, false}, {`,"cnpj":"00000000000191","cnpj":"00000000000191"`, false}, {`,"unknown":""`, false}} {
		body := `{"slug":"synthetic","legal_name":"Synthetic","plan_id":"00000000-0000-7000-8000-000000000001"` + test.extra + "}"
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var input appcontract.NetworkInput
		ok := decodeNetworkJSON(httptest.NewRecorder(), r, &input, []string{"slug", "legal_name", "plan_id"}, true)
		if ok != test.valid {
			t.Fatal("incorrect optional network document/strict JSON contract")
		}
	}
}
