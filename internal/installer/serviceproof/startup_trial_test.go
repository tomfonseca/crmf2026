package serviceproof

import (
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestStartupTrialIsExactAgentOnlyAndPartOfOriginalTarget(t *testing.T) {
	p := samplePlan()
	before, _ := p.Digest()
	id := uuid.New()
	p.StartupTrial = &id
	if !p.Valid() {
		t.Fatal("valid agent startup trial rejected")
	}
	command, e := p.CommandLine()
	if e != nil || !strings.HasSuffix(command, " --update-trial "+id.String()) {
		t.Fatal("trial absent from exact command")
	}
	after, _ := p.Digest()
	if after == before {
		t.Fatal("trial not bound to plan")
	}
	raw, _ := json.Marshal(p)
	decoded, e := DecodePlan(raw)
	if e != nil || decoded.StartupTrial == nil || *decoded.StartupTrial != id {
		t.Fatal("trial codec")
	}
	zero := uuid.Nil
	p.StartupTrial = &zero
	if p.Valid() {
		t.Fatal("nil trial accepted")
	}
	p.Service = Updater
	p.Executable = `C:\Program Files\CRMF\updater.exe`
	p.ServiceSIDType = 0
	p.StartupTrial = &id
	if p.Valid() {
		t.Fatal("updater accepted agent diagnostic mode")
	}
}
