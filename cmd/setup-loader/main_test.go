package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/crmf/crmf/internal/setupbundle"
)

func TestNoOperationalEntry(t *testing.T) {
	for _, args := range [][]string{nil, {"--run"}, {"--elevate"}, {"--stage"}, {"--force"}, {"--inspect-bundle", "outside"}, {"synthetic-untrusted-value"}} {
		var out, diagnostic bytes.Buffer
		if run(args, &out, &diagnostic) != 2 || out.Len() != 0 || strings.Contains(diagnostic.String(), "synthetic-untrusted-value") {
			t.Fatal("unexpected operational/argument output")
		}
	}
}

func TestInspectionRequiresCompleteEmbeddedBundle(t *testing.T) {
	oldPayload, oldPins := payload, pins
	defer func() { payload, pins = oldPayload, oldPins }()
	payload, pins = nil, nil
	var out, diagnostic bytes.Buffer
	if run([]string{"--inspect-bundle"}, &out, &diagnostic) != 1 || out.Len() != 0 {
		t.Fatal("missing payload accepted")
	}
	source := fstest.MapFS{}
	for _, name := range setupbundle.Names() {
		data := []byte("synthetic public test bytes: " + name)
		digest := sha256.Sum256(data)
		source[name] = &fstest.MapFile{Data: data}
		pins = append(pins, setupbundle.Entry{Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:])})
	}
	payload = source
	out.Reset()
	diagnostic.Reset()
	if run([]string{"--inspect-bundle"}, &out, &diagnostic) != 0 || diagnostic.Len() != 0 {
		t.Fatal("valid inspection failed")
	}
	var result map[string]any
	if json.Unmarshal(out.Bytes(), &result) != nil || result["files"] != float64(8) {
		t.Fatal("report missing")
	}
	for _, key := range []string{"managed_execution", "elevation_requested", "operational_approved", "custody_accepted"} {
		if result[key] != false {
			t.Fatal("inspection granted authority")
		}
	}
}
