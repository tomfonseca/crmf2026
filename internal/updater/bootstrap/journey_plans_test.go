package bootstrap

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/installer/serviceproof"
)

func TestJourneyPlansPublicContractRejectsUnknownSecretAndAuthorityFields(t *testing.T) {
	p := JourneyPlans{Protocol: journeyPlansProtocol, Updater: serviceproof.Plan{Service: serviceproof.Updater, Executable: `C:\Program Files\CRMF\updater.exe`, StateRoot: `C:\ProgramData\CRMF-Updater`, ExecutableSHA256: strings.Repeat("a", 64)}}
	if !p.Valid() {
		t.Fatal("invalid fixture")
	}
	raw, _ := json.Marshal(p)
	var got JourneyPlans
	if e := decode(raw, &got, 8192); e != nil || !got.Valid() {
		t.Fatal("public plan roundtrip", e)
	}
	for _, name := range []string{"password", "pair_code", "seed", "token", "private_key", "ciphertext", "actual_account_verified", "agent_ready", "command"} {
		injected := append([]byte(`{"`+name+`":"synthetic-forbidden",`), raw[1:]...)
		if e := decode(injected, &got, 8192); e == nil {
			t.Fatal("secret/authority selector accepted", name)
		}
	}
	p.AgentVersion = "0.2.0"
	if p.Valid() {
		t.Fatal("version without bound agent service accepted")
	}
	p.AgentVersion = ""
	p.Protocol = "installer-plans/v2"
	if p.Valid() {
		t.Fatal("unknown protocol accepted")
	}
}
