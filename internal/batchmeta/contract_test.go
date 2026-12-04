package batchmeta_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/apiclient/ingestcontract"
)

func TestEmbeddedOpenAPIMatchesV2Announcement(t *testing.T) {
	doc, err := ingestcontract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	schema := doc.Components.Schemas["BatchAnnouncement"].Value
	required := []string{"schema_version", "stream", "track", "sha256", "size_bytes", "row_count", "window_from", "window_to", "connector_version"}
	if len(schema.Required) != len(required) {
		t.Fatal("v1 required fields changed")
	}
	for i, name := range required {
		if schema.Required[i] != name {
			t.Fatal("v1 required fields changed")
		}
	}
	if len(schema.Properties) != 12 {
		t.Fatal("announcement must expose exactly the 12 versioned fields")
	}
	for _, body := range []string{valid, announcementV2(snapshotFields), announcementV2(deltaFields)} {
		a, err := batchmeta.Decode(strings.NewReader(body))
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
		if err = schema.VisitJSON(value); err != nil {
			t.Fatal("versioned encoder disagrees with OpenAPI", err)
		}
	}
}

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
	// Keep an explicit method/path allowlist: a stale path count must neither
	// reject implemented handlers nor silently admit an unrelated new surface.
	expected := map[string][]string{
		"/healthz":                                        {"GET"},
		"/v1/devices/pair":                                {"POST"},
		"/v1/devices/challenge":                           {"POST"},
		"/v1/devices/token":                               {"POST"},
		"/v1/devices/pair-state/challenge":                {"POST"},
		"/v1/devices/pair-state/confirm":                  {"POST"},
		"/v1/devices/config":                              {"GET"},
		"/v1/devices/heartbeat":                           {"POST"},
		"/v1/devices/capture-authorization":               {"GET"},
		"/v1/devices/install/prevalidate":                 {"POST"},
		"/v1/devices/updater/heartbeats":                  {"POST"},
		"/v1/devices/updater/heartbeats/{observation_id}": {"GET"},
		"/v1/batches":                                     {"POST"},
		"/v1/batches/cold":                                {"POST"},
		"/v1/batches/cold/{day}/{generation}":             {"GET"},
		"/v1/batches/inline":                              {"POST"},
		"/v1/batches/by-request/{id}":                     {"GET"},
		"/v1/batches/{id}":                                {"GET"},
		"/v1/batches/{id}/content":                        {"PUT"},
		"/v1/batches/{id}/complete":                       {"POST"},
		"/v1/batches/{id}/processing":                     {"GET", "POST"},
	}
	if len(doc.Paths.Map()) != len(expected) {
		t.Fatal("contract must contain only health and implemented isolated machine handlers")
	}
	for path, methods := range expected {
		item := doc.Paths.Find(path)
		if item == nil || len(item.Operations()) != len(methods) {
			t.Fatalf("implemented contract methods differ for %s", path)
		}
		for _, method := range methods {
			if item.Operations()[method] == nil {
				t.Fatalf("implemented contract missing %s %s", method, path)
			}
		}
	}
	for _, path := range []string{"/v1/devices/pair", "/v1/devices/challenge", "/v1/devices/token", "/v1/devices/pair-state/challenge", "/v1/devices/pair-state/confirm"} {
		if doc.Paths.Find(path) == nil {
			t.Fatal("implemented device contract missing")
		}
	}
	for _, path := range []string{"/v1/devices/config", "/v1/devices/heartbeat", "/v1/devices/capture-authorization", "/v1/devices/updater/heartbeats", "/v1/devices/updater/heartbeats/{observation_id}"} {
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
	for _, path := range []string{"/v1/batches/cold", "/v1/batches/cold/{day}/{generation}", "/v1/batches", "/v1/batches/inline", "/v1/batches/by-request/{id}", "/v1/batches/{id}", "/v1/batches/{id}/content", "/v1/batches/{id}/complete", "/v1/batches/{id}/processing"} {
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
