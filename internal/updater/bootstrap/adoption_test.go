package bootstrap

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/google/uuid"
)

func TestAgentAdoptionPlanIsBoundedCanonicalPublicMetadata(t *testing.T) {
	identity := fixtureProfile().Identity
	p := AgentPlan{Protocol: "agent-adoption/v1", InstallationID: uuid.New(), AgentRoot: filepath.Join(t.TempDir(), "agent"), Profile: managed.Profile{ExpectedDeviceID: &identity.DeviceID, ExpectedTenantID: identity.TenantID, ExpectedStoreID: identity.StoreID, Origin: fixtureProfile().Origin, IntervalSeconds: 5400, Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "crmf_reader", SourceStore: 4, Timezone: "America/Sao_Paulo"}}}
	raw, _ := json.Marshal(p)
	decoded, e := DecodeAgentPlan(raw)
	if e != nil {
		t.Fatal("canonical plan invalid", e)
	}
	first, _ := p.Digest()
	second, _ := decoded.Digest()
	if first != second {
		t.Fatal("plan changed by decode")
	}
	for _, bad := range [][]byte{
		[]byte("null"), append(bytes.Clone(raw), []byte(" {}")...), []byte(strings.Repeat(" ", 4097)),
		bytes.Replace(raw, []byte(`"protocol":`), []byte(`"Protocol":`), 1),
		bytes.Replace(raw, []byte(`"protocol":`), []byte(`"password":"synthetic-secret","protocol":`), 1),
		bytes.Replace(raw, []byte(`"protocol":`), []byte(`"protocol":"agent-adoption/v1","protocol":`), 1),
		bytes.Replace(raw, []byte(`"agent-adoption/v1"`), []byte(`null`), 1),
	} {
		if _, e = DecodeAgentPlan(bad); e == nil {
			t.Fatal("ambiguous/secret-bearing plan accepted")
		}
	}
	q := p
	q.InstallationID = uuid.New()
	third, _ := q.Digest()
	if third == first {
		t.Fatal("installation binding omitted")
	}
	q = p
	q.AgentRoot += "-different"
	third, _ = q.Digest()
	if third == first {
		t.Fatal("target binding omitted")
	}
}
