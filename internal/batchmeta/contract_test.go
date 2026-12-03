package batchmeta_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
)

func TestEmbeddedOpenAPIMatchesAnnouncement(t *testing.T) {
	doc, err := ingestcontract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}
	schema := doc.Components.Schemas["BatchAnnouncement"]
	if schema == nil || schema.Value == nil {
		t.Fatal("embedded announcement schema missing")
	}
	a, err := batchmeta.Decode(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err = json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	if err = schema.Value.VisitJSON(value); err != nil {
		t.Fatal("canonical encoder disagrees with OpenAPI", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatal("not an object")
	}
	object["tenant_id"] = "synthetic-forbidden-selector"
	if err = schema.Value.VisitJSON(object); err == nil {
		t.Fatal("OpenAPI allows caller-selected tenant")
	}
	if len(doc.Paths.Map()) != 13 || doc.Paths.Find("/healthz") == nil {
		t.Fatal("contract must contain only health and implemented isolated machine handlers")
	}
	for _, path := range []string{"/v1/devices/pair", "/v1/devices/challenge", "/v1/devices/token", "/v1/devices/pair-state/challenge", "/v1/devices/pair-state/confirm"} {
		if doc.Paths.Find(path) == nil {
			t.Fatal("implemented device contract missing")
		}
	}
	for _, path := range []string{"/v1/devices/config", "/v1/devices/heartbeat"} {
		item := doc.Paths.Find(path)
		if item == nil {
			t.Fatal("implemented observation contract missing")
		}
		for _, operation := range item.Operations() {
			if operation.Security == nil || len(*operation.Security) != 1 {
				t.Fatal("observation lacks explicit device authentication")
			}
			if _, ok := (*operation.Security)[0]["deviceBearer"]; !ok {
				t.Fatal("wrong observation credential realm")
			}
		}
	}
	for _, path := range []string{"/v1/batches", "/v1/batches/by-request/{id}", "/v1/batches/{id}", "/v1/batches/{id}/content", "/v1/batches/{id}/complete"} {
		item := doc.Paths.Find(path)
		if item == nil {
			t.Fatal("implemented isolated raw reception contract missing")
		}
		for _, operation := range item.Operations() {
			if operation.Security == nil || len(*operation.Security) != 1 {
				t.Fatal("raw operation lacks explicit device authentication")
			}
		}
	}
	status := doc.Components.Schemas["RawReceptionStatus"]
	if status == nil || status.Value == nil || len(status.Value.Properties["deletion_authorized"].Value.Enum) != 1 || status.Value.Properties["deletion_authorized"].Value.Enum[0] != false {
		t.Fatal("raw receipt must never grant local deletion")
	}
}
