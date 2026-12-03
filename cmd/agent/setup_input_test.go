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
	"github.com/crmf/crmf/internal/agent/setupinput"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/google/uuid"
)

func TestSetupPipeInputPrecedesAllStateAccess(t *testing.T) {
	for _, command := range []string{"pair", "setup-init", "setup-diagnose"} {
		t.Run(command, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "absent")
			secret := []byte("synthetic-not-echoed")
			args := []string{command, "--state", root, "--setup-input", "pipe-v1"}
			if command != "pair" {
				args = append(args, "--profile", "nonexistent-synthetic-profile")
			}
			called := false
			var out, stderr bytes.Buffer
			code := run(context.Background(), args, &out, &stderr, dependencies{setupInput: func(p byte) ([]byte, error) { called = true; return secret, setupinput.ErrInput }, password: func() ([]byte, error) { t.Fatal("console fallback"); return nil, nil }})
			if code != 1 || !called {
				t.Fatal("pipe gate not executed")
			}
			if _, err := os.Lstat(root); !os.IsNotExist(err) {
				t.Fatal("state touched")
			}
			if bytes.Contains(stderr.Bytes(), []byte("synthetic-not-echoed")) || bytes.Contains(out.Bytes(), []byte("synthetic-not-echoed")) {
				t.Fatal("input echoed")
			}
			if !bytes.Equal(secret, make([]byte, len(secret))) {
				t.Fatal("input retained")
			}
		})
	}
}
func TestSetupPipeDiagnosesBeforeCreation(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "absent")
	profile := filepath.Join(dir, "profile.json")
	device := uuid.New()
	p := managed.Profile{ExpectedDeviceID: &device, ExpectedTenantID: uuid.New(), ExpectedStoreID: uuid.New(), Origin: "https://ingest.synthetic.invalid", Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "synthetic_reader", SourceStore: 1, Timezone: "America/Sao_Paulo"}, IntervalSeconds: 5400}
	data, _ := json.Marshal(p)
	if os.WriteFile(profile, data, 0600) != nil {
		t.Fatal("profile")
	}
	secret := []byte("synthetic-password")
	called := false
	code := run(context.Background(), []string{"setup-init", "--state", root, "--profile", profile, "--setup-input", "pipe-v1"}, &bytes.Buffer{}, &bytes.Buffer{}, dependencies{setupInput: func(purpose byte) ([]byte, error) {
		if purpose != setupinput.Password {
			t.Fatal("purpose")
		}
		return secret, nil
	}, password: func() ([]byte, error) { t.Fatal("fallback"); return nil, nil }, diagnose: func(_ context.Context, _ source.Config, password []byte) (source.Report, error) {
		called = true
		if string(password) != "synthetic-password" {
			t.Fatal("input changed")
		}
		return source.Report{}, errors.New("synthetic denied")
	}})
	if code != 1 || !called {
		t.Fatal("diagnostic gate")
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatal("state created")
	}
	if !bytes.Equal(secret, make([]byte, len(secret))) {
		t.Fatal("secret retained")
	}
}
func TestSetupDiagnosisNeverCreatesIdentity(t *testing.T) {
	for _, denied := range []bool{false, true} {
		dir := t.TempDir()
		root := filepath.Join(dir, "absent")
		profile := filepath.Join(dir, "profile.json")
		device := uuid.New()
		p := managed.Profile{ExpectedDeviceID: &device, ExpectedTenantID: uuid.New(), ExpectedStoreID: uuid.New(), Origin: "https://ingest.synthetic.invalid", Source: source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "synthetic_reader", SourceStore: 1, Timezone: "America/Sao_Paulo"}, IntervalSeconds: 5400}
		data, _ := json.Marshal(p)
		if err := os.WriteFile(profile, data, 0600); err != nil {
			t.Fatal(err)
		}
		secret := []byte("synthetic-password")
		var out, stderr bytes.Buffer
		calls := 0
		code := run(context.Background(), []string{"setup-diagnose", "--state", root, "--profile", profile, "--setup-input", "pipe-v1"}, &out, &stderr, dependencies{setupInput: func(byte) ([]byte, error) { return secret, nil }, password: func() ([]byte, error) { t.Fatal("fallback"); return nil, nil }, diagnose: func(_ context.Context, c source.Config, password []byte) (source.Report, error) {
			calls++
			if c.SourceStore != 1 || string(password) != "synthetic-password" {
				t.Fatal("diagnosis input")
			}
			if denied {
				return source.Report{}, errors.New("synthetic denied")
			}
			return source.Report{}, nil
		}})
		want := 0
		if denied {
			want = 1
		}
		if code != want || calls != 1 {
			t.Fatal("diagnosis outcome", code)
		}
		if _, err := os.Lstat(root); !os.IsNotExist(err) {
			t.Fatal("diagnosis touched state")
		}
		if !bytes.Equal(secret, make([]byte, len(secret))) || bytes.Contains(out.Bytes(), []byte("synthetic-password")) || bytes.Contains(stderr.Bytes(), []byte("synthetic-password")) {
			t.Fatal("secret retained/echoed")
		}
		if !denied && !bytes.Contains(out.Bytes(), []byte(`"identity_created":false`)) {
			t.Fatal("ambiguous result")
		}
	}
}

func TestSetupInputCapabilitiesAndExplicitMode(t *testing.T) {
	var out bytes.Buffer
	if run(context.Background(), []string{"setup-input-capabilities"}, &out, &bytes.Buffer{}, dependencies{}) != 0 || !json.Valid(out.Bytes()) {
		t.Fatal("capabilities")
	}
	for _, args := range [][]string{{"pair", "--state", "unused", "--setup-input", "unknown"}, {"agent-status", "--state", "unused", "--setup-input", "pipe-v1"}, {"init", "--state", "unused", "--profile", "unused", "--setup-input", "pipe-v1"}} {
		if run(context.Background(), args, &bytes.Buffer{}, &bytes.Buffer{}, dependencies{}) != 2 {
			t.Fatal("implicit input mode")
		}
	}
}
