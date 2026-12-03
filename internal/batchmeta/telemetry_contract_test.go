package batchmeta_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
)

func TestEmbeddedTelemetryMatchesClosedVersionedCodec(t *testing.T) {
	doc, e := ingestcontract.GetSpec()
	if e != nil {
		t.Fatal(e)
	}
	if e = doc.Validate(context.Background()); e != nil {
		t.Fatal(e)
	}
	schema := doc.Components.Schemas["DeviceHeartbeat"].Value
	for _, h := range []agentcontrol.Heartbeat{{Schema: 1, AgentVersion: "dev", Arch: "386"}, {Schema: 2, AgentVersion: "dev", Arch: "amd64", Telemetry: &agentcontrol.Telemetry{}}, {Schema: 2, AgentVersion: "1.2.3", Arch: "386", Telemetry: &agentcontrol.Telemetry{Spool: &agentcontrol.SpoolUsage{TotalBytes: 123}, Disk: &agentcontrol.DiskUsage{Total: 100, Free: 0, Available: 0}}}} {
		b, e := json.Marshal(h)
		if e != nil {
			t.Fatal(e)
		}
		var value any
		_ = json.Unmarshal(b, &value)
		if e = schema.VisitJSON(value); e != nil {
			t.Fatal("OpenAPI disagrees with telemetry codec", e)
		}
		if _, e = agentcontrol.DecodeHeartbeat(b); e != nil {
			t.Fatal(e)
		}
	}
}
