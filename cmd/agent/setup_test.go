package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/managed"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/google/uuid"
)

func TestSetupDiagnosesBeforeCreatingIdentityOrState(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "new-state")
	profile := filepath.Join(dir, "profile.json")
	device := uuid.New()
	p := managed.Profile{ExpectedDeviceID: &device, ExpectedTenantID: uuid.New(), ExpectedStoreID: uuid.New(), Origin: "https://ingest.synthetic.invalid", Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "synthetic_reader", SourceStore: 1, Timezone: "America/Sao_Paulo"}, IntervalSeconds: 5400}
	data, _ := json.Marshal(p)
	if os.WriteFile(profile, data, 0600) != nil {
		t.Fatal("synthetic profile")
	}
	password := []byte("synthetic-password-never-echo")
	called := false
	var out, stderr bytes.Buffer
	code := run(context.Background(), []string{"setup-init", "--state", root, "--profile", profile}, &out, &stderr, dependencies{password: func() ([]byte, error) { return password, nil }, diagnose: func(_ context.Context, c source.Config, pw []byte) (source.Report, error) {
		called = true
		if c != p.Source || !bytes.Equal(pw, []byte("synthetic-password-never-echo")) {
			t.Fatal("source changed")
		}
		return source.Report{}, errors.New("synthetic-password-never-echo: driver detail must remain private")
	}})
	if code != 1 || !called || !bytes.Contains(stderr.Bytes(), []byte("CRMF_SETUP_FAILURE_STEP=setup_source_diagnosis")) {
		t.Fatal("diagnostic gate/stage not confirmed")
	}
	if _, e := os.Lstat(root); !os.IsNotExist(e) {
		t.Fatal("identity/state created before diagnostic confirmation")
	}
	if bytes.Contains(out.Bytes(), []byte("synthetic-password")) || bytes.Contains(stderr.Bytes(), []byte("synthetic-password")) {
		t.Fatal("password echoed")
	}
	for _, v := range password {
		if v != 0 {
			t.Fatal("password buffer retained")
		}
	}
}
